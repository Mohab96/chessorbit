// Package engine wraps a Stockfish subprocess speaking UCI over stdio.
package engine

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ErrTimeout = errors.New("engine timeout")

const (
	handshakeTimeout = 10 * time.Second
	evalTimeout      = 30 * time.Second
	hashMB           = 256
)

// Eval holds the engine's verdict for one position. CP/Mate are from the side
// to move's perspective (UCI convention); the caller converts to White POV.
type Eval struct {
	CP       int
	Mate     int
	HasMate  bool
	BestMove string
}

// Available reports whether the engine binary can be found.
func Available(path string) bool {
	_, err := exec.LookPath(path)
	return err == nil
}

type Engine struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	path   string
	depth  int
	dead   bool
	mu     sync.Mutex
}

// Start launches the engine and performs the UCI handshake.
func Start(path string, depth int) (*Engine, error) {
	cmd := exec.Command(path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start stockfish (%s): %w", path, err)
	}
	e := &Engine{cmd: cmd, stdin: stdin, reader: bufio.NewReaderSize(stdout, 1<<20), path: path, depth: depth}

	if err := e.send("uci"); err != nil {
		e.Kill()
		return nil, err
	}
	if _, err := e.waitFor("uciok", handshakeTimeout); err != nil {
		e.Kill()
		return nil, fmt.Errorf("uci handshake: %w", err)
	}
	for _, opt := range []string{
		"setoption name Threads value 1",
		fmt.Sprintf("setoption name Hash value %d", hashMB),
		"isready",
	} {
		if err := e.send(opt); err != nil {
			e.Kill()
			return nil, err
		}
	}
	if _, err := e.waitFor("readyok", handshakeTimeout); err != nil {
		e.Kill()
		return nil, fmt.Errorf("engine ready: %w", err)
	}
	return e, nil
}

func (e *Engine) Dead() bool { return e.dead }

// EvalFEN runs "go depth N" at the given FEN and returns the last score and
// the best move. On timeout or crash the engine is killed and an error
// returned; the caller must discard it.
func (e *Engine) EvalFEN(fen string) (Eval, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.dead {
		return Eval{}, errors.New("engine is dead")
	}
	if err := e.send("position fen " + fen); err != nil {
		e.Kill()
		return Eval{}, err
	}
	if err := e.send(fmt.Sprintf("go depth %d", e.depth)); err != nil {
		e.Kill()
		return Eval{}, err
	}

	var ev Eval
	deadline := time.Now().Add(evalTimeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			e.Kill()
			return Eval{}, ErrTimeout
		}
		line, err := e.readLine(remaining)
		if err != nil {
			e.Kill()
			return Eval{}, err
		}
		switch {
		case strings.HasPrefix(line, "info "):
			parseInfo(line, &ev)
		case strings.HasPrefix(line, "bestmove"):
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[1] != "(none)" {
				ev.BestMove = fields[1]
			}
			return ev, nil
		}
	}
}

func parseInfo(line string, ev *Eval) {
	fields := strings.Fields(line)
	for i := 0; i+2 < len(fields); i++ {
		if fields[i] != "score" {
			continue
		}
		switch fields[i+1] {
		case "cp":
			if v, err := strconv.Atoi(fields[i+2]); err == nil {
				ev.CP = v
				ev.HasMate = false
			}
		case "mate":
			if v, err := strconv.Atoi(fields[i+2]); err == nil {
				ev.Mate = v
				ev.HasMate = true
			}
		}
	}
}

func (e *Engine) send(cmd string) error {
	_, err := io.WriteString(e.stdin, cmd+"\n")
	return err
}

// waitFor reads until a line containing token arrives or the timeout passes.
func (e *Engine) waitFor(token string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return "", ErrTimeout
		}
		line, err := e.readLine(remaining)
		if err != nil {
			return "", err
		}
		if strings.Contains(line, token) {
			return line, nil
		}
	}
}

// readLine reads a line with a deadline. The reader goroutine is abandoned on
// timeout — safe because the caller always kills the process afterwards.
func (e *Engine) readLine(timeout time.Duration) (string, error) {
	type result struct {
		line string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := e.reader.ReadString('\n')
		ch <- result{strings.TrimRight(line, "\r\n"), err}
	}()
	select {
	case r := <-ch:
		return r.line, r.err
	case <-time.After(timeout):
		return "", ErrTimeout
	}
}

// Kill terminates the process immediately.
func (e *Engine) Kill() {
	e.dead = true
	if e.stdin != nil {
		_ = e.stdin.Close()
	}
	if e.cmd != nil && e.cmd.Process != nil {
		_ = e.cmd.Process.Kill()
		_ = e.cmd.Wait()
	}
}

// Close gracefully quits the engine (or kills it after 2 seconds).
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.dead {
		return
	}
	e.dead = true
	_ = e.send("quit")
	_ = e.stdin.Close()
	done := make(chan struct{})
	go func() {
		_ = e.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		if e.cmd.Process != nil {
			_ = e.cmd.Process.Kill()
		}
	}
}

// Pool is a fixed set of engines handed out one game at a time.
type Pool struct {
	ch    chan *Engine
	path  string
	depth int
}

func NewPool(path string, size, depth int) (*Pool, error) {
	if size < 1 {
		size = 1
	}
	p := &Pool{ch: make(chan *Engine, size), path: path, depth: depth}
	started := make([]*Engine, 0, size)
	for i := 0; i < size; i++ {
		e, err := Start(path, depth)
		if err != nil {
			for _, s := range started {
				s.Close()
			}
			return nil, err
		}
		started = append(started, e)
	}
	for _, e := range started {
		p.ch <- e
	}
	return p, nil
}

// Acquire blocks until an engine is free or the context ends.
func (p *Pool) Acquire(ctx context.Context) (*Engine, error) {
	select {
	case e := <-p.ch:
		return e, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Release returns an engine; dead engines are replaced asynchronously.
func (p *Pool) Release(e *Engine) {
	if e == nil {
		return
	}
	if e.Dead() {
		go func() {
			ne, err := Start(p.path, p.depth)
			if err == nil {
				select {
				case p.ch <- ne:
				default:
					ne.Close()
				}
			}
		}()
		return
	}
	select {
	case p.ch <- e:
	default:
		e.Close()
	}
}

// Close shuts down all currently idle engines.
func (p *Pool) Close() {
	for {
		select {
		case e := <-p.ch:
			e.Close()
		default:
			return
		}
	}
}
