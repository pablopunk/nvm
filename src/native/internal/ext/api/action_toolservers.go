package api

import (
	"errors"
	"fmt"
)

// validateToolServerCredential checks that a credential action names a server and a secret or env reference, a
// sign-in, or the client ID of one.
func validateToolServerCredential(credential *ToolServerCredential) error {
	if credential == nil || credential.Server == "" || credential.Name == "" {
		return errors.New("a tool server credential action needs a server and a reference name")
	}
	switch credential.Kind {
	case ToolServerCredentialSecret, ToolServerCredentialEnv, ToolServerCredentialOAuth, ToolServerCredentialOAuthClient:
		return nil
	}
	return fmt.Errorf("tool server credential kind %q must be secret, env, oauth or oauth-client", credential.Kind)
}

// validateToolServerConfig checks that an edit names its server and that add and paste name the preview to run.
func validateToolServerConfig(a Action) error {
	switch a.Op {
	case ToolServerConfigEdit:
		if a.Target == "" {
			return errors.New("a tool server edit needs the server it changes")
		}
	case ToolServerConfigAdd, ToolServerConfigPaste:
		if a.Ref == nil || a.Ref.ID == "" {
			return errors.New("a tool server add or paste needs the action that shows its preview")
		}
	default:
		return fmt.Errorf("tool server config op %q must be add, paste or edit", a.Op)
	}
	return nil
}
