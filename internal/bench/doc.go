// Package bench is the toolkit-neutral half of the desktop benchmark: a
// deterministic IRC scenario, a frame recorder and the phase runner. Each
// desktop client supplies a Host that feeds lines through its normal ingestion
// path and reports frames to the Recorder.
//
// Nothing here runs unless a client's entry point sees IRKKI_BENCH set. The
// same files live, byte for byte, on the bench-fyne and gio-ui branches.
package bench
