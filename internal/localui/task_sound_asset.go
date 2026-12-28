package localui

// TaskSoundAsset reads one of the bundled task cues for native playback.
func TaskSoundAsset(kind string) []byte {
	switch kind {
	case "success", "error", "question":
		data, _ := assets.ReadFile("assets/task-" + kind + ".wav")
		return data
	default:
		return nil
	}
}
