package middleware

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizePresentedTokenKey(t *testing.T) {
	require.Equal(t, "plain-token", normalizePresentedTokenKey("Bearer plain-token"))
	require.Equal(t, "abc-def-ghi", normalizePresentedTokenKey("sk-abc-def-ghi"))
	require.Equal(t, "abc-def-ghi", normalizePresentedTokenKey("Bearer sk-abc-def-ghi"))
}

func TestTokenLookupCandidatesPrefersFullKeyAndKeepsLegacyFallback(t *testing.T) {
	require.Equal(t, []string{"abc-def-ghi", "abc"}, tokenLookupCandidates("Bearer sk-abc-def-ghi"))
	require.Equal(t, []string{"plainvalue"}, tokenLookupCandidates("plainvalue"))
	require.Nil(t, tokenLookupCandidates(""))
}
