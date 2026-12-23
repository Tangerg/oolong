// Package ssh runs an Oolong program in a session of a charm.land/ssh server.
//
// Call server.SetOption(adapter.Install) before Serve and after all other options for PTYs.
// In the handler of a session call [Adapter.Bind] and [Terminal.Open], and set the [Host]
// in program.ScreenConfig or program.InlineConfig. Close it after Run returns.
// Authentication, the channel and the exit status stay with the application.
package ssh
