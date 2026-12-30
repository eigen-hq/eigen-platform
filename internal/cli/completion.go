package cli

import "github.com/spf13/cobra"

func (a *app) completionCmd(root *cobra.Command) *cobra.Command {
	c := &cobra.Command{Use: "completion <bash|zsh|fish|powershell>", Short: say("Have the shell complete commands and names"), Args: takes(1), ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		Example: "source <(" + Name + " completion bash)\n" + Name + " completion fish > ~/.config/fish/completions/" + Name + ".fish",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return missing(cmd, "bash, zsh, fish, powershell")
			}
			if a.json {
				return &failure{code: exitUsage, Title: say("This is a script for the shell"), Detail: say("Leave --json out.")}
			}
			switch args[0] {
			case "bash":
				return root.GenBashCompletionV2(a.out, true)
			case "zsh":
				return root.GenZshCompletion(a.out)
			case "fish":
				return root.GenFishCompletion(a.out, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(a.out)
			}
			return &failure{code: exitUsage, Title: say("%s is no shell this knows", quote(args[0])), Detail: "bash, zsh, fish, powershell"}
		}}
	return c
}

// commandOf is the command that does an operation, for the steps the API
// names in a failure (E-519).
var commandOf = map[string]string{
	"listApps": "apps list", "listUpdates": "apps update", "listCatalog": "apps catalog", "listChanges": "changes list", "listInbox": "inbox",
	"listAllBackups": "backups list", "createBackups": "backups create", "listUsers": "people list", "listGroups": "groups list",
	"listNodes": "machines list", "cellHealth": "status", "whoami": "whoami", "createTask": "ask",
}
