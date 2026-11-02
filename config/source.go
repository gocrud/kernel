package config

import (
	"flag"
	"os"
	"strings"

	"github.com/gocrud/kernel"
)

// Compile-time assertions.
var (
	_ kernel.Source = (*fileSource)(nil)
	_ kernel.Source = (*mapSource)(nil)
	_ kernel.Source = (*envSource)(nil)
	_ kernel.Source = (*flagSource)(nil)
)

// fileSource reads a configuration file, choosing the codec by extension.
type fileSource struct {
	path     string
	optional bool
}

func (s *fileSource) Name() string { return s.path }

func (s *fileSource) Load() (map[string]any, error) {
	m, err := decodeFile(s.path)
	if err != nil && s.optional && os.IsNotExist(err) {
		return map[string]any{}, nil
	}
	return m, err
}

// mapSource serves an in-memory map.
type mapSource struct {
	m    map[string]any
	name string
}

func (s *mapSource) Name() string { return s.name }
func (s *mapSource) Load() (map[string]any, error) {
	return s.m, nil
}

// envSource maps environment variables to dotted keys. The prefix only selects
// which variables contribute and is removed before mapping; the remaining name
// is lower-cased, every "__" becomes a literal underscore and a single "_"
// separates key levels. With prefix "APP_", APP_SERVER_PORT therefore becomes
// server.port and APP_SERVER_CORS__ORIGINS becomes server.cors_origins (the
// key of a `config:"cors_origins"` field).
type envSource struct {
	prefix string
}

func (s *envSource) Name() string { return "env(" + s.prefix + ")" }

func (s *envSource) Load() (map[string]any, error) {
	out := make(map[string]any)
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if s.prefix != "" {
			if !strings.HasPrefix(k, s.prefix) {
				continue
			}
			k = strings.TrimPrefix(k, s.prefix)
		}
		if k == "" {
			continue
		}
		out[envKey(k)] = v
	}
	return out, nil
}

// escapedUnderscore marks an underscore that belongs to the key itself.
const escapedUnderscore = "\x00"

// envKey converts an environment variable name (prefix already removed) into a
// dotted configuration key: "__" is a literal underscore, "_" is a level
// separator.
func envKey(name string) string {
	k := strings.ReplaceAll(name, "__", escapedUnderscore)
	k = strings.ReplaceAll(k, "_", ".")
	k = strings.ReplaceAll(k, escapedUnderscore, "_")
	return strings.ToLower(k)
}

// flagSource maps set command-line flags to keys. keyFor translates a flag name
// into a configuration key; nil keeps the flag name verbatim (dots are allowed
// in flag names).
type flagSource struct {
	fs     *flag.FlagSet
	keyFor func(name string) string
}

func (s *flagSource) Name() string { return "flag" }

func (s *flagSource) Load() (map[string]any, error) {
	out := make(map[string]any)
	if s.fs == nil {
		return out, nil
	}
	s.fs.Visit(func(f *flag.Flag) {
		key := f.Name
		if s.keyFor != nil {
			key = s.keyFor(key)
		}
		if key == "" {
			return
		}
		out[key] = f.Value.String()
	})
	return out, nil
}
