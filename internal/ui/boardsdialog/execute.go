package boardsdialog

// execute sends one board action and applies its answer to the dialog that
// started it, even if another host has since been selected.
func execute(a App, d *State, method string, p, out any, done func()) {
	if d.Busy || d.Host == nil || d.Host.Client == nil {
		return
	}
	cl := d.Host.Client
	d.Busy = true
	d.Err = ""
	go func() {
		err := cl.Call(method, p, out)
		a.Main(func() {
			if a.BoardsAskNow() != d {
				return
			}
			d.Busy = false
			if err != nil {
				d.Err = err.Error()
				return
			}
			done()
		})
	}()
}
