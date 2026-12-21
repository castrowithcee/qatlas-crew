package pty

// Start starts a program in a new pseudoterminal on the current platform.
func Start(opts Options) (Terminal, error) {
	if len(opts.Command) == 0 {
		opts.Command = DefaultCommand()
	}
	if opts.Size == (Size{}) {
		opts.Size = Size{Cols: DefaultCols, Rows: DefaultRows}
	}
	return startNative(opts)
}

// Native is the Starter for the current platform.
type Native struct{}

// Start implements Starter.
func (Native) Start(opts Options) (Terminal, error) { return Start(opts) }
