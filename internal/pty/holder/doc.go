// Package holder keeps programs running in a process of their own. The host
// side (Serve) owns the pseudoterminals, the client side (Connect) offers them
// to the server as pty.Starter and pty.Terminal. When the server goes away,
// the programs go on and the host keeps collecting their output, so that the
// next server can attach to them and rebuild their screens.
//
// The host never interprets output: a fault in the terminal emulator cannot
// reach it.
//
// # Protocol
//
// The host outlives updates, so a newer server talks to an older host. The
// format is therefore separate from internal/proto and grows only by
// additions: both sides ignore frame types, operations and fields they do not
// know, and a request with an unknown operation gets an error reply. A new
// version number is only for changes that break this. testdata/dialog.txt
// records the format.
//
// A frame is a payload length (4 bytes, big endian), a type byte and the
// payload of at most 8 MiB:
//
//	1 control  both   JSON, see message
//	2 output   host   new output of the program
//	3 input    client input for the program, at most pty.InputQueueBytes
//	4 state    both   state bytes of the checkpoint that follows or precedes
//	5 history  host   repeated output
//
// The client begins with "hello" and its range of versions. The host answers
// "welcome" with the version to use, or with an error and closes. Then the
// client sends requests with an id, and the host answers each with "reply" and
// the same id, not always in order.
//
// "list" and "stop" need nothing else. After "start" or "attach" the
// connection belongs to one program:
//
//   - attach is answered with a reply that describes the checkpoint, a state
//     frame unless it is empty, then "size" messages and history frames in
//     their order, and "live". Everything after that is new.
//   - The host sends output up to window bytes beyond the position of the last
//     "ack". So neither side ever waits for a reader of the other's caller.
//   - The host confirms every input frame with "accepted" once the terminal has
//     taken it. The client keeps the unconfirmed input within the limits of
//     pty.Terminal, the host closes the connection of one that does not.
//   - "exit" tells how the program ended, "eof" that all output has been sent.
//     They come in either order.
//   - A state frame goes with the "checkpoint" request behind it.
//   - "kill" ends the program and forgets it.
//
// Positions count the bytes a program has printed since its start.
package holder
