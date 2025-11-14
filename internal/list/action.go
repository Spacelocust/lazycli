package list

func onError(err error) string {
	if err != nil {
		return "❌ Error: " + err.Error()
	}

	return "✅ Operation completed successfully!"
}

// func OpenInEditor(path string) tea.Cmd {
// 	editor := os.Getenv("EDITOR")
// 	if editor == "" {
// 		editor = "nano"
// 	}

// 	return tea.ExecProcess(c, func(err error) tea.Msg {
// 		return ErrorMsg{err}
// 	})
// }
