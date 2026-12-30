package model

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
)

var cubeSubject = regexp.MustCompile("^[a-f0-9-]{36}$")
var cubeHTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
	DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
		if addr == "slo:80" {
			return (&net.Dialer{}).DialContext(ctx, "unix", common.GetEnvOrDefaultString("CUBE_SLO_SOCKET", "/cube/slo.sock"))
		}
		return (&net.Dialer{}).DialContext(ctx, "unix", common.GetEnvOrDefaultString("CUBE_STATUS_SOCKET", "/cube/status.sock"))
	},
}}

// CubeConfigured preserves upstream authentication on installations without
// Cube ID. A partially configured deployment still requires directory checks.
func CubeConfigured() bool {
	return os.Getenv("CUBE_INTERNAL_DOMAIN") != "" || os.Getenv("CUBE_EXTERNAL_DOMAIN") != "" || os.Getenv("CUBE_SLO_TOKEN") != ""
}

// CubeAllowed uses the stored binding only. Never accept a subject from a caller.
func CubeAllowed(r *http.Request, id int) bool {
	return CubeRole(r, id, nil)
}
func CubeRole(r *http.Request, id int, role *int) bool {
	return cubeRole(r, id, role, nil)
}

// CubeTokenAllowed checks the local replica's revocation cutoff for bound users.
func CubeTokenAllowed(r *http.Request, token *Token) bool {
	return token != nil && cubeRole(r, token.UserId, nil, &token.CreatedTime)
}

func cubeRole(r *http.Request, id int, role *int, issued *int64) bool {
	if !CubeConfigured() {
		return id > 0
	}
	ctx := r.Context()
	var u User
	if id <= 0 || DB.WithContext(ctx).Select("oidc_id").First(&u, id).Error != nil {
		return false
	}
	if u.OidcId == "" {
		return true
	}
	if !cubeSubject.MatchString(u.OidcId) {
		return false
	}
	path := "/ai/"
	if d := os.Getenv("CUBE_EXTERNAL_DOMAIN"); d != "" && r.Host == common.GetEnvOrDefaultString("CUBE_EXTERNAL_HOST","ai"+os.Getenv("CUBE_HOST_SUFFIX")+"."+d) {
		path = "/ai/external/"
	}
	effective, err := lookupCubeCredential(ctx, path, u.OidcId, issued)
	if err != nil || effective == 0 {
		return false
	}
	if role != nil {
		*role = effective
	}
	return true
}

// Directory views use the bound subject's service role, independent of the viewer's host.
func CubeDirectoryRole(ctx context.Context, u *User) (int, error) {
	if !CubeConfigured() || u.OidcId == "" {
		return u.Role, nil
	}
	return lookupCubeRole(ctx, "/ai/", u.OidcId)
}
func lookupCubeRole(ctx context.Context, path, subject string) (int, error) {
	return lookupCubeCredential(ctx, path, subject, nil)
}
func lookupCubeCredential(ctx context.Context, path, subject string, issued *int64) (int, error) {
	if !cubeSubject.MatchString(subject) {
		return 0, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost"+path+subject, nil)
	if err != nil {
		return 0, err
	}
	res, err := cubeHTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if issued != nil && (res.StatusCode == 200 || res.StatusCode == 201) {
		cutoff, err := strconv.ParseInt(res.Header.Get("X-Cube-Revoked-Through"), 10, 64)
		if err != nil || cutoff < 0 || *issued <= cutoff {
			return 0, nil
		}
	}
	switch res.StatusCode {
	case 403:
		return 0, nil
	case 200:
		return common.RoleCommonUser, nil
	case 201:
		if res.Header.Get("X-Cube-AI-Role") == "root" {
			return common.RoleRootUser, nil
		}
		return common.RoleAdminUser, nil
	default:
		return 0, errors.New("Cube ID unavailable")
	}
}

// CubeWebSession is only used with server-side OIDC sessions, never API keys.
func CubeWebSession(s *UserSession, action string) bool {
	return CubeSessionStatus(s, action) == http.StatusNoContent
}

// CubeSessionStatus distinguishes a revoked browser session from an unavailable edge.
func CubeSessionStatus(s *UserSession, action string) int {
	if s.LoginMethod != "oauth:oidc" || (!CubeConfigured() && s.CubeSession == "") {
		return http.StatusNoContent
	}
	return cubeSessionStatus(s, action)
}

func cubeSessionStatus(s *UserSession, action string) int {
	if s.CubeSession == "" {
		return http.StatusUnauthorized
	}
	var user User
	if !cubeSubject.MatchString(s.CubeSession) || DB.Select("oidc_id").First(&user, s.UserID).Error != nil || !cubeSubject.MatchString(user.OidcId) {
		return http.StatusServiceUnavailable
	}
	req, err := http.NewRequest(http.MethodPost, "http://slo/slo/"+action, nil)
	if err != nil {
		return http.StatusServiceUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("CUBE_SLO_TOKEN"))
	req.Header.Set("X-Cube-Subject", user.OidcId)
	req.Header.Set("X-Cube-Session", s.CubeSession)
	res, err := cubeHTTP.Do(req)
	if err != nil {
		return http.StatusServiceUnavailable
	}
	defer res.Body.Close()
	return res.StatusCode
}

// Reclaim stale login slots without treating a transport error as revocation.
func SweepCubeSessions(userID int) {
	if os.Getenv("CUBE_SLO_TOKEN") == "" {
		return
	}
	query := DB.Where("login_method = ? AND status = ? AND expires_at > ?", "oauth:oidc", UserSessionStatusActive, time.Now().Unix())
	if userID > 0 {
		query = query.Where("user_id = ?", userID)
	}
	var sessions []UserSession
	if query.Find(&sessions).Error != nil {
		return
	}
	results := map[string]int{}
	for i := range sessions {
		s := &sessions[i]
		code, ok := results[s.CubeSession]
		if !ok {
			code = cubeSessionStatus(s, "check")
			results[s.CubeSession] = code
		}
		if code == http.StatusServiceUnavailable {
			return
		}
		if code == http.StatusUnauthorized {
			if _, err := RevokeUserSession(s.UserID, s.SID, "cube_session_ended"); err != nil {
				return
			}
		}
	}
}

// CubeKeySnapshot is display-only. Authorization still uses CubeTokenAllowed.
type CubeKeySnapshot struct {
	unknown bool
	through int64
	reasons []struct {
		After   int64
		Through int64
		Reason  string
	}
}

func (s CubeKeySnapshot) Status(created int64) string {
	if s.unknown {
		return "unknown"
	}
	if s.through == 0 || created > s.through {
		return ""
	}
	for _, r := range s.reasons {
		if created > r.After && created <= r.Through && r.Through <= s.through &&
			(r.Reason == "revoked" || r.Reason == "disabled") {
			return r.Reason
		}
	}
	return "invalidated"
}

// LoadCubeKeySnapshot reads the local replica once per non-empty page.
func LoadCubeKeySnapshot(ctx context.Context, owner int) CubeKeySnapshot {
	var s CubeKeySnapshot
	if !CubeConfigured() {
		return s
	}
	unknown := CubeKeySnapshot{unknown: true}
	var user User
	if owner <= 0 || DB.WithContext(ctx).Select("oidc_id").First(&user, owner).Error != nil {
		return unknown
	}
	if user.OidcId == "" {
		return s
	}
	if !cubeSubject.MatchString(user.OidcId) {
		return unknown
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/ai/"+user.OidcId, nil)
	if err != nil {
		return unknown
	}
	req.Header.Set("X-Cube-Key-Status", "1")
	res, err := cubeHTTP.Do(req)
	if err != nil {
		return unknown
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 201 {
		return unknown
	}
	s.through, err = strconv.ParseInt(res.Header.Get("X-Cube-Revoked-Through"), 10, 64)
	if err != nil || s.through < 0 {
		return unknown
	}
	if raw := res.Header.Get("X-Cube-Key-Reasons"); raw != "" {
		if common.Unmarshal([]byte(raw), &s.reasons) != nil {
			s.reasons = nil
		}
	}
	return s
}
