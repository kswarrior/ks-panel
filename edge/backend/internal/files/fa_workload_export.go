package files

// Temporary profiling exports for fast-anything. Removed after porting.

func FAWorkloadParseLS(raw []byte) []Entry { return parseLS(raw) }

func FAWorkloadParsePortableStat(raw []byte) []Entry { return parsePortableStat(raw) }
