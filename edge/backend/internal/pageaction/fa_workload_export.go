package pageaction

// Temporary profiling exports for fast-anything. Removed after porting.

func FAWorkloadParseArchiveNameList(raw string) ([]string, error) { return parseArchiveNameList(raw) }

func FAWorkloadParseTarListTotal(raw string) int64 { return parseTarListTotal(raw) }

func FAWorkloadParseLsOutput(raw string) []FileEntry { return parseLsOutput(raw) }
