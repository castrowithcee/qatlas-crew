// Package proto is the wire protocol between a Crew client and a Crew server.
// It runs over any byte stream: a local socket or pipe, or a remote stream.
// The package depends on no other package of the program.
//
// # Session
//
// A session starts with a negotiation, then carries frames in both directions.
// Paths in messages always mean the machine of the server.
//
// # Frames
//
// Every frame is a 5 byte header followed by the payload:
//
//	length  uint32, big endian, payload bytes only
//	type    uint8
//
// The payload is at most MaxFrame (2 MiB) bytes. The length is checked before
// any memory is reserved for the payload. Frame types:
//
//	1 control  payload is one JSON object (Message, or Hello during negotiation)
//	2 screen   payload is one binary screen frame, see below
//	3 ping     empty payload, answered with a pong
//	4 pong     empty payload
//	5 image    payload is one binary image chunk, see below
//	6 placements  payload is one binary list of placements, see below
//
// A reader that sees an unknown type, a size over the limit, a truncated
// frame or an invalid payload fails with an error and the connection is
// closed. This never affects other connections or the process.
//
// # Negotiation
//
// The client sends a Hello as its first control frame. The server replies with
// a Hello of kind "welcome" that carries the agreed version and the
// capabilities both sides have, or with an error Message. The agreed version
// is the lower of both versions and must not be below either side's minimum.
// Only the common capabilities may be used afterwards. The negotiation frames
// are limited to 64 KiB. The welcome may also name the operating system of the
// server, which an older server leaves out.
//
// # Messages
//
// A Message has a kind: "request" (id, method, params), "response" (id and a
// result or an error), "event" (method as name, seq as a running number,
// params) and "error" (an error not tied to a response, optionally with the
// id of the request). Unknown JSON fields are ignored.
//
// # Screen frames
//
// All integers are big endian. A screen frame starts with:
//
//	kind        uint8   1 full screen, 2 change against a base revision,
//	                    plus 128 if a link table follows the header, only
//	                    with the capability CapScreenLinks
//	pane        uint8 length (1..64), then that many bytes of opaque pane id
//	revision    uint64  revision this frame leads to, never 0
//	base        uint64  for kind 2 the revision the change applies to, else 0
//	cols, rows  uint16 each, 1..MaxDim
//	cursor x,y  uint16 each, inside the screen
//	cursor      uint8   bit 0 visible, bit 1 blinking, bits 2 to 4 shape
//	                    (0 block, 1 bar, 2 underline, 3 hollow block, 4 that
//	                    of the user's terminal, only with the capability
//	                    CapCursorDefault)
//	mouse       uint8   0 the program wants no mouse, 1 buttons and wheel,
//	                    2 also motion without a button
//	                    bit 7 the program wants positions in pixels, only
//	                    set when the capability CapPixelMouse was agreed
//	                    bit 6 the program wants every key as an escape code,
//	                    only set when the capability CapAllKeys was agreed
//	offset      uint32  rows of scrollback below the view
//	total       uint32  rows including the visible ones, not below offset
//	selection   uint8   0 none, 1 followed by start x, start y, end x, end y
//	                    (uint16 each), inside the screen, in reading order
//
// A link table is a uint16 count (1..MaxLinks), then for each address a uint16
// length and that many bytes, see SafeLink, MaxLinkBytes in all, no address
// twice. Every entry is used by a cell, first uses in table order.
//
// A full screen then holds cols*rows cells in row order. A change holds
// lines: uint16 count, then for each line uint16 row (strictly ascending),
// followed by cols cells. A cell is:
//
//	attrs  uint16  bit set, see the Attr constants, unknown bits are invalid.
//	       Bit 15 says that the cell ends with a link. AttrMatch and
//	       AttrCurrentMatch are only set when the capability
//	       CapScreenMatches was agreed
//	fg, bg 4 bytes each: kind (0 default, 1 palette index in byte 2,
//	       2 RGB in bytes 2 to 4)
//	underline, only if attrs has AttrUnderline: style uint8 (1 single,
//	       2 double, 3 curly, 4 dotted, 5 dashed) and a color like fg
//	text   uint8 length (0..32), then UTF-8 bytes of one grapheme cluster
//	link   only with bit 15 of attrs: uint16 index into the link table
//
// A change only applies to a view at exactly its base revision, with the same
// pane and size. Otherwise View.Apply reports ErrGap and the client asks for
// a full screen with the request MethodScreenResync. Changes are only sent
// when the capability CapScreenDelta was agreed.
//
// # Background
//
// With the capability CapBackground a client can ask to be in the background,
// also from the start. It then gets events and responses, but no screen, image
// or placements frame. The response to going there comes after the last of
// these frames. With it both sides forget every view, image and list of
// placements of the connection. After the change back to the foreground the
// server sends full screens and all placed images again, as to a new client.
// Without the capability a client is always in the foreground.
//
// # Handover
//
// A server that leaves its programs to another one sends the event
// "server.handover", whose params are empty, to every attached client with the
// capability CapHandover. From then on it takes no new connections. It leaves as
// soon as these clients have closed theirs, or after a moment. A client keeps
// what it has not saved first, and connects again once there is a server.
// Without the capability a client only sees its connection end.
//
// # Files to and from other machines
//
// With the capability CapTransfer the server answers the methods
// "files.transfer.*", see package api. Servers do not know each other: a client
// reads from one and writes to the other, with many requests under way at a
// time. It uses a connection for this alone, for the frames of one connection
// wait for each other. Contents travel as base64 in the JSON of ordinary
// requests, in parts far below MaxFrame. Parts and answers may pass each other.
// What has not arrived completely is gone with the connection.
//
// # Comparing folders
//
// With the capability CapFileSums the server answers the method "files.sum",
// see package api. A client compares the folders of two machines itself: it
// lists them with "files.list" and has each machine compute the checksums of its
// own files, so no content is transferred for that. Files that count as the same
// by size and time are only checked with "files.readable", which a server has
// with CapFilesReadable. It uses the connection it has
// for files to and from other machines.
//
// # Image frames
//
// Both kinds are only sent when the capability CapScreenImages was agreed; a
// peer that receives one without it treats it as a protocol error. All
// integers are big endian, and both start with
//
//	pane        uint8 length (1..64), then that many bytes of opaque pane id
//
// An image chunk then holds:
//
//	key         uint64  names the pixels, changes when they change
//	width       uint32  1..MaxImageSide
//	height      uint32  1..MaxImageSide
//	format      uint8   1 RGB, 2 RGBA, 8 bits per channel, straight alpha
//	total       uint32  width*height*3 or 4, at most MaxImageBytes
//	offset      uint32  position of the data in the image
//	data        the rest of the payload, 1..ImageChunkBytes, within total
//
// The chunk at offset 0 starts an image, or starts it again. Every other chunk
// continues it at the number of bytes sent so far, with the same size, format
// and total. Frames of other kinds, panes and images may come in between.
//
// A list of placements then holds:
//
//	revision    uint64  of the screen the list belongs to, never 0
//	count       uint16  0..MaxPlacements, then that many placements in drawing
//	                    order:
//	  key                           uint64
//	  id                            uint32  placement ID of the program or 0
//	  col, row                      int32   top left cell, may be negative
//	  offset x, y                   uint32  pixels from the top left of the cell
//	  cols, rows                    uint32  cells covered
//	  width, height                 uint32  pixels to draw
//	  source x, y, width, height    uint32  part of the image to draw
//	  z                             int32
//	  layer                         uint8   0 above the text, 1 behind it
//	kept        uint8   0..MaxKeptImages, then that many keys (uint64) of
//	                    images that are not placed now but stay
//
// The list is the whole state of the pane. The receiver forgets every image,
// finished or not, whose key is neither placed nor kept, so both sides know
// what the receiver holds and pixels are sent only once, unless the receiver
// was in the background. A sender therefore sends the list naming a key before
// its pixels, and stops sending an image that a later list drops. A placement
// whose pixels are not complete cannot be shown yet. A receiver holds at most
// MaxImageBytes of images per pane and fails on a chunk that would exceed it.
// See ImageStore.
//
// Example files in testdata pin the byte format.
package proto
