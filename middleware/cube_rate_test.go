package middleware

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCubeV1OnlyLimit(t *testing.T) {
	require.NoError(t, i18n.Init())
	before, redis := common.CubeV1OnlyRateLimit, common.RedisEnabled
	enabled, minutes := setting.ModelRequestRateLimitEnabled, setting.ModelRequestRateLimitDurationMinutes
	total, success := setting.ModelRequestRateLimitCount, setting.ModelRequestRateLimitSuccessCount
	groups := setting.ModelRequestRateLimitGroup
	t.Cleanup(func() {
		common.CubeV1OnlyRateLimit, common.RedisEnabled = before, redis
		setting.ModelRequestRateLimitEnabled, setting.ModelRequestRateLimitDurationMinutes = enabled, minutes
		setting.ModelRequestRateLimitCount, setting.ModelRequestRateLimitSuccessCount = total, success
		setting.ModelRequestRateLimitGroup = groups
	})
	common.CubeV1OnlyRateLimit, common.RedisEnabled = true, false
	setting.ModelRequestRateLimitEnabled, setting.ModelRequestRateLimitDurationMinutes = true, 1
	setting.ModelRequestRateLimitCount, setting.ModelRequestRateLimitSuccessCount = 600, 0
	setting.ModelRequestRateLimitGroup = map[string][2]int{}
	r := gin.New()
	user := 8100000 + int(modelRateLimitTestUsers.Add(1))*2
	r.Use(func(c *gin.Context) { c.Set("id", user) })
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	r.GET("/api/user/auth/refresh", rateLimitFactory(1, 60, "cube-ip"), userRateLimitFactory(1, 60, "cube-user"), EmailVerificationRateLimit(), ok)
	for _, path := range []string{"/v1/responses", "/v1/chat/completions", "/v1beta/models/demo", "/api/plugin"} {
		r.GET(path, ModelRequestRateLimit(), ok)
	}
	hit := func(path string, want int) {
		t.Helper()
		got := performRateLimitRequest(r, path, "127.0.0.1:"+strconv.Itoa(1000+user%1000))
		require.Equal(t, want, got.Code, path)
	}
	for i := 0; i < 600; i++ {
		hit("/api/user/auth/refresh", 200)
		hit("/v1beta/models/demo", 200)
		hit("/api/plugin", 200)
		if i%2 == 0 {
			hit("/v1/responses", 200)
		} else {
			hit("/v1/chat/completions", 200)
		}
	}
	hit("/v1/responses", 429)
	hit("/v1/chat/completions", 429)
	hit("/api/user/auth/refresh", 200)
	hit("/v1beta/models/demo", 200)
	user++
	hit("/v1/chat/completions", 200)
}
