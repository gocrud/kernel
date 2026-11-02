// Package config provides the built-in configuration options for
// AppBuilder.Config[T] and the standalone kernel.LoadConfig function.
//
//	import (
//	    "github.com/gocrud/kernel"
//	    config "github.com/gocrud/kernel/config"
//	)
//
//	b.Config[AppConfig]("app",
//	    config.WithDefaults(func(c *AppConfig) { c.Port = 8080 }),
//	    config.WithFile("./config/app.yaml"),
//	    config.WithEnv("APP_"),
//	    config.WithReloadable,
//	)
package config

import (
	"flag"
	"fmt"

	"github.com/gocrud/kernel"
)

// optionFunc adapts a closure to the kernel.ConfigOption interface.
type optionFunc func(spec *kernel.BindSpec)

func (f optionFunc) Apply(spec *kernel.BindSpec) { f(spec) }

// WithFile adds a configuration file, decoded by extension (.json/.yaml/.yml/.toml).
// Under WithReloadable, the file is watched with fsnotify and reloaded on change.
// A missing file fails the build; use WithOptionalFile to tolerate it.
func WithFile(path string) kernel.ConfigOption {
	return fileOption(path, false)
}

// WithOptionalFile is WithFile for files that may legitimately be absent (per-
// environment overrides, unpackaged deployments): a missing file contributes no
// keys instead of failing the build. Under WithReloadable the path stays
// watched, so creating the file later is picked up.
func WithOptionalFile(path string) kernel.ConfigOption {
	return fileOption(path, true)
}

func fileOption(path string, optional bool) kernel.ConfigOption {
	return optionFunc(func(spec *kernel.BindSpec) {
		spec.Sources = append(spec.Sources, &fileSource{path: path, optional: optional})
		spec.FilePaths = append(spec.FilePaths, path)
	})
}

// WithMap adds an in-memory map source.
func WithMap(m map[string]any) kernel.ConfigOption {
	return optionFunc(func(spec *kernel.BindSpec) {
		spec.Sources = append(spec.Sources, &mapSource{m: m, name: "map"})
	})
}

// WithEnv adds the environment variables whose names start with prefix. The
// prefix only filters and is stripped before mapping; then "__" becomes a
// literal underscore and "_" a level separator, so with prefix "APP_" the
// variable APP_SERVER_PORT maps to server.port and APP_SERVER_CORS__ORIGINS to
// server.cors_origins. Values are strings; slice fields accept a
// comma-separated list.
func WithEnv(prefix string) kernel.ConfigOption {
	return optionFunc(func(spec *kernel.BindSpec) {
		spec.Sources = append(spec.Sources, &envSource{prefix: prefix})
	})
}

// WithFlag adds the currently-set flags of fs. By default the flag name is the
// configuration key; the optional keyFor argument maps a flag name to a dotted
// key or path, so short CLI names such as --port can feed server.port. Return
// "" from keyFor to drop a flag.
func WithFlag(fs *flag.FlagSet, keyFor ...func(name string) string) kernel.ConfigOption {
	return optionFunc(func(spec *kernel.BindSpec) {
		src := &flagSource{fs: fs}
		if len(keyFor) > 0 {
			src.keyFor = keyFor[0]
		}
		spec.Sources = append(spec.Sources, src)
	})
}

// WithStrict fails the build when a source contributes a key that no field of T
// binds to, which turns silent typos ("prot" instead of "port", or a key
// spelled for a tag that is not used) into errors. Free-form targets (map and
// interface fields) accept every key and are never reported.
var WithStrict kernel.ConfigOption = optionFunc(func(spec *kernel.BindSpec) { spec.Strict = true })

// WithSource adds any custom kernel.Source.
func WithSource(s kernel.Source) kernel.ConfigOption {
	return optionFunc(func(spec *kernel.BindSpec) {
		spec.Sources = append(spec.Sources, s)
	})
}

// WithReloadable opts the binding into dynamic updates: *kernel.ConfigMonitor[T]
// is registered in addition to *kernel.Config[T], and file sources (fsnotify)
// plus WatchSource implementations (push) trigger automatic reloads. Disabled
// by default. Reload failures keep the previous value and are reported to the
// logger and the optional WithOnReloadError callback.
var WithReloadable kernel.ConfigOption = optionFunc(func(spec *kernel.BindSpec) { spec.Reloadable = true })

// WithOnReloadError registers a callback for reload failures (parse errors, I/O
// errors, binding errors). The previous value is kept on failure.
func WithOnReloadError(fn func(error)) kernel.ConfigOption {
	return optionFunc(func(spec *kernel.BindSpec) { spec.OnReloadError = fn })
}

// defaultsOption carries typed default callbacks. It implements
// kernel.DefaultsApplier so the callbacks are applied directly to the binding
// target without leaking a boxed func(any) into the public kernel.BindSpec.
type defaultsOption[T any] struct {
	fns []func(*T)
}

func (o *defaultsOption[T]) Apply(spec *kernel.BindSpec) {
	// Default callbacks travel via ApplyDefaults, keeping BindSpec free of type-erased
	// callbacks; Apply is a no-op on the spec.
}

func (o *defaultsOption[T]) ApplyDefaults(target any) {
	t := target.(*T)
	for _, fn := range o.fns {
		fn(t)
	}
}

// WithDefaults applies typed default values before any source is merged: keys not
// provided by any source keep their default value.
func WithDefaults[T any](fns ...func(*T)) kernel.ConfigOption {
	return &defaultsOption[T]{fns: fns}
}

// WithNormalize applies normalization callbacks after all sources are merged and
// bound to T, in registration order. Typical uses: turning empty strings back
// into defaults, trimming trailing slashes, expanding "~". A returned error
// fails the build wrapped in *kernel.ConfigError.
func WithNormalize[T any](fns ...func(*T) error) kernel.ConfigOption {
	return &normalizeOption[T]{fns: fns}
}

// WithValidate applies validation callbacks after normalization, in
// registration order; cross-field checks (host vs addr, min < max) belong here.
// A returned error fails the build wrapped in *kernel.ConfigError.
func WithValidate[T any](fns ...func(*T) error) kernel.ConfigOption {
	return &validateOption[T]{fns: fns}
}

// normalizeOption carries typed normalization callbacks. Like defaultsOption it
// implements a kernel interface (kernel.Normalizer) so the spec stays free of
// type-erased callbacks.
type normalizeOption[T any] struct {
	fns []func(*T) error
}

func (o *normalizeOption[T]) Apply(spec *kernel.BindSpec) {}

func (o *normalizeOption[T]) Normalize(target any) error {
	t, ok := target.(*T)
	if !ok {
		return fmt.Errorf("config: WithNormalize[%T] applied to a %T binding", *new(T), target)
	}
	for _, fn := range o.fns {
		if err := fn(t); err != nil {
			return err
		}
	}
	return nil
}

// validateOption carries typed validation callbacks (kernel.Validator).
type validateOption[T any] struct {
	fns []func(*T) error
}

func (o *validateOption[T]) Apply(spec *kernel.BindSpec) {}

func (o *validateOption[T]) Validate(target any) error {
	t, ok := target.(*T)
	if !ok {
		return fmt.Errorf("config: WithValidate[%T] applied to a %T binding", *new(T), target)
	}
	for _, fn := range o.fns {
		if err := fn(t); err != nil {
			return err
		}
	}
	return nil
}
