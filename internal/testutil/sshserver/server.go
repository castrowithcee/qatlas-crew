// Package sshserver is an SSH server on a local port for tests of what reaches it with an installed ssh.
package sshserver

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Options change what the server offers, the zero value takes the usual.
type Options struct {
	// KeyExchanges replaces those the server offers, such as with ones without post-quantum protection.
	KeyExchanges []string
}

// Server lets in the one key that ClientConfig writes. It answers every command with "ran COMMAND" and status 0, and
// forwards connections, as a jump host does.
type Server struct {
	config    *ssh.ServerConfig
	port      int
	hostKey   ssh.PublicKey
	clientPEM []byte

	attempts atomic.Int32
	mu       sync.Mutex
	commands []string
	conns    []net.Conn
	wait     sync.WaitGroup
}

// Start serves until the test ends.
func Start(t testing.TB, o Options) *Server {
	t.Helper()
	host, _ := newKey(t)
	client, private := newKey(t)
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{hostKey: host.PublicKey(), clientPEM: pem.EncodeToMemory(block)}
	allowed := string(client.PublicKey().Marshal())
	s.config = &ssh.ServerConfig{
		Config: ssh.Config{KeyExchanges: o.KeyExchanges},
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) != allowed {
				return nil, errors.New("unknown key")
			}
			return nil, nil
		},
		AuthLogCallback: func(ssh.ConnMetadata, string, error) { s.attempts.Add(1) },
	}
	s.config.AddHostKey(host)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.port = listener.Addr().(*net.TCPAddr).Port
	s.wait.Go(func() { s.accept(listener) })
	t.Cleanup(func() {
		_ = listener.Close()
		s.mu.Lock()
		for _, c := range s.conns {
			_ = c.Close()
		}
		s.mu.Unlock()
		s.wait.Wait()
	})
	return s
}

func newKey(t testing.TB) (ssh.Signer, ed25519.PrivateKey) {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer, private
}

// Attempts is how often a client has tried to log in.
func (s *Server) Attempts() int { return int(s.attempts.Load()) }

// Commands are those that clients have run.
func (s *Server) Commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...)
}

// Target is the host of the file of ClientConfig.
const Target = "crew-test"

// ClientConfig writes an ssh configuration with the key and the known host key of the server, and returns its path.
// With it, ssh reaches the server as Target and uses no file of the user.
func (s *Server) ClientConfig(t testing.TB) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(s.HostBlock(t, Target)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// HostBlock is the part of an ssh configuration that reaches the server as name, with lines added to it. Its files
// are written anew for each call.
func (s *Server) HostBlock(t testing.TB, name string, lines ...string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	key := write("key", s.clientPEM)
	known := write("known_hosts", fmt.Appendf(nil, "[127.0.0.1]:%d %s", s.port, ssh.MarshalAuthorizedKey(s.hostKey)))
	quoted := func(path string) string { return `"` + filepath.ToSlash(path) + `"` }
	return strings.Join(append(append([]string{
		"Host " + name,
		"HostName 127.0.0.1",
		"Port " + strconv.Itoa(s.port),
		"User test",
		"IdentityFile " + quoted(key),
		"IdentitiesOnly yes",
		"IdentityAgent none",
		"UserKnownHostsFile " + quoted(known),
		"GlobalKnownHostsFile " + quoted(known),
	}, lines...), ""), "\n  ") + "\n"
}

// forward connects a channel to the address it asks for, on this machine only.
func (s *Server) forward(offered ssh.NewChannel) {
	var to struct {
		Host string
		Port uint32
		From string
		Orig uint32
	}
	if ssh.Unmarshal(offered.ExtraData(), &to) != nil || to.Host != "127.0.0.1" {
		_ = offered.Reject(ssh.Prohibited, "only to this machine")
		return
	}
	conn, err := net.Dial("tcp", net.JoinHostPort(to.Host, strconv.Itoa(int(to.Port))))
	if err != nil {
		_ = offered.Reject(ssh.ConnectionFailed, "cannot connect")
		return
	}
	defer conn.Close()
	channel, requests, err := offered.Accept()
	if err != nil {
		return
	}
	defer channel.Close()
	s.wait.Go(func() { ssh.DiscardRequests(requests) })
	s.wait.Go(func() {
		_, _ = io.Copy(conn, channel)
		_ = conn.Close()
	})
	_, _ = io.Copy(channel, conn)
}

func (s *Server) accept(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns = append(s.conns, conn)
		s.mu.Unlock()
		s.wait.Go(func() { s.serve(conn) })
	}
}

func (s *Server) serve(conn net.Conn) {
	defer conn.Close()
	_, channels, requests, err := ssh.NewServerConn(conn, s.config)
	if err != nil {
		return
	}
	s.wait.Go(func() { ssh.DiscardRequests(requests) })
	for offered := range channels {
		if offered.ChannelType() == "direct-tcpip" {
			s.wait.Go(func() { s.forward(offered) })
			continue
		}
		if offered.ChannelType() != "session" {
			_ = offered.Reject(ssh.UnknownChannelType, "only sessions and forwards")
			continue
		}
		channel, asked, err := offered.Accept()
		if err != nil {
			return
		}
		s.wait.Go(func() { s.session(channel, asked) })
	}
}

func (s *Server) session(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for r := range requests {
		if r.Type != "exec" || len(r.Payload) < 4 {
			_ = r.Reply(false, nil)
			continue
		}
		command := string(r.Payload[4:])
		s.mu.Lock()
		s.commands = append(s.commands, command)
		s.mu.Unlock()
		_ = r.Reply(true, nil)
		_, _ = io.WriteString(channel, "ran "+command+"\n")
		_, _ = channel.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, 0))
		return
	}
}
