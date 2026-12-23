package oauth

import "testing"

func TestCubeInstanceOrigins(t *testing.T) {
	t.Setenv("CUBE_INTERNAL_DOMAIN", "internal.example.org")
	t.Setenv("CUBE_EXTERNAL_DOMAIN", "external.example.org")
	t.Setenv("CUBE_HOST_SUFFIX", "-test")
	for side, domain := range map[string]string{"INTERNAL": "internal.example.org", "EXTERNAL": "external.example.org"} {
		host := "ai2." + domain
		t.Setenv("CUBE_"+side+"_HOST", host)
		origin, idp := CubeOrigins(host)
		if origin != "https://"+host || idp != "https://id-test."+domain+"/application/o/authorize/" {
			t.Fatal(origin, idp)
		}
	}
}
