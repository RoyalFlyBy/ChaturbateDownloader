package chaturbate_downloader

import "strings"

// NormalizeArgs turns a bare --watch, one with no room after it, into the watch command,
// which records every room the site announces. The base gives every target flag a value,
// so --watch by itself would otherwise be a mistake of the command line.
func NormalizeArgs(args []string) []string {
	for i, arg := range args {
		if arg == "--" {
			break
		}
		switch arg {
		case "--watch", "-watch":
			if i+1 == len(args) || strings.HasPrefix(args[i+1], "-") {
				return prependWatch(args, i)
			}
		case "--watch=", "-watch=":
			return prependWatch(args, i)
		}
	}
	return args
}

func prependWatch(args []string, i int) []string {
	rest := make([]string, 0, len(args))
	rest = append(rest, "watch")
	rest = append(rest, args[:i]...)
	return append(rest, args[i+1:]...)
}
