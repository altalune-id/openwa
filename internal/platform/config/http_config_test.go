package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWalkEnvKeys_ClientIPHeader(t *testing.T) {
	for _, k := range WalkEnvKeys(EnvPrefix) {
		if k.YAML == "http.clientIPHeader" {
			require.Equal(t, "OPENWA_HTTP_CLIENT_IP_HEADER", k.Key)
			require.Equal(t, "string", k.Kind)
			return
		}
	}
	t.Fatal("http.clientIPHeader is not in the env key walk")
}

func TestLoad_ClientIPHeaderBindsFromEnv(t *testing.T) {
	withRequiredEnv(t)
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	t.Setenv("OPENWA_HTTP_CLIENT_IP_HEADER", "X-Real-Ip")

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, "X-Real-Ip", cfg.HTTP.ClientIPHeader)
}

func TestValidate_ClientIPHeaderIsAHeaderToken(t *testing.T) {
	c := validMessagingCfg()
	require.Empty(t, c.HTTP.ClientIPHeader)
	require.NoError(t, c.Validate())
	c.HTTP.ClientIPHeader = "X-Real-Ip"
	require.NoError(t, c.Validate())
	for _, bad := range []string{"X Real Ip", "X-Real-Ip:", "X-Real-Ip\r\n"} {
		c.HTTP.ClientIPHeader = bad
		err := c.Validate()
		require.True(t, IsHTTPClientIPHeaderInvalidError(err), "%q: got %v", bad, err)
		require.ErrorContains(t, err, "OPENWA_HTTP_CLIENT_IP_HEADER")
	}
}
