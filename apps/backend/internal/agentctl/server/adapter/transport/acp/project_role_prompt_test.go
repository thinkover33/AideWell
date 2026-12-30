package acp

import (
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"
)

func TestProjectNativeRolePromptSessionWire(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		advertises, resume, fallback bool
		role                         string
	}{
		{name: "load with append", advertises: true, role: "trusted Coordinator role"},
		{name: "resume with append", advertises: true, resume: true, role: "trusted Worker role"},
		{name: "resume load fallback with append", advertises: true, resume: true, fallback: true, role: "trusted Coordinator role"},
		{name: "old provider retains kickoff fallback", role: "trusted Coordinator role"},
		{name: "ordinary task no system append", advertises: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, fake := newSessionResumeAdapter(t, true, tc.resume)
			a.cfg.ProjectRoleInstructions = tc.role
			if tc.advertises {
				a.capabilities.SessionCapabilities.SystemPrompt = &acpsdk.SessionSystemPromptCapabilities{}
			}
			check := func(prompt *acpsdk.SystemPrompt) {
				t.Helper()
				if !tc.advertises || tc.role == "" {
					require.Nil(t, prompt)
					return
				}
				require.NotNil(t, prompt)
				require.Equal(t, acpsdk.SystemPromptModeAppend, prompt.Mode)
				require.Equal(t, []acpsdk.ContentBlock{acpsdk.TextBlock(tc.role)}, prompt.Content)
			}
			_, err := a.NewSession(t.Context(), nil)
			require.NoError(t, err)
			check(fake.newRequest.SystemPrompt)
			_, err = a.ResetSession(t.Context(), nil)
			require.NoError(t, err)
			check(fake.newRequest.SystemPrompt)
			if tc.fallback {
				fake.resumeError = acpsdk.NewMethodNotFound(acpsdk.AgentMethodSessionResume)
			}
			require.NoError(t, a.LoadSession(t.Context(), "saved-session", nil))
			if tc.resume {
				check(fake.resumeRequest.SystemPrompt)
			}
			if !tc.resume || tc.fallback {
				check(fake.loadRequest.SystemPrompt)
			}
			if tc.resume && !tc.fallback {
				require.NoError(t, a.ResumeSession(t.Context(), "saved-session", nil))
				check(fake.resumeRequest.SystemPrompt)
			}
		})
	}
}
