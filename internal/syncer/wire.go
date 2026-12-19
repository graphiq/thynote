package syncer

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strings"
	"time"
)

// The conversation between two computers, on a connection TLS has already
// secured. It's strictly turn-based: one side asks and the other answers,
// then they swap, so neither can block waiting on the other.

const (
	protocolVersion = 1
	maxFrame        = 128 << 20
	batchBytes      = 4 << 20
	ioTimeout       = 60 * time.Second
)

type wire struct {
	c net.Conn
}

func (w wire) frame(b []byte) error {
	w.c.SetDeadline(time.Now().Add(ioTimeout))
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(b)))
	if _, err := w.c.Write(size[:]); err != nil {
		return err
	}
	if len(b) == 0 {
		return nil
	}
	_, err := w.c.Write(b)
	return err
}

func (w wire) read() ([]byte, error) {
	w.c.SetDeadline(time.Now().Add(ioTimeout))
	var size [4]byte
	if _, err := io.ReadFull(w.c, size[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(size[:])
	if n > maxFrame {
		return nil, errors.New("the other computer sent too much at once")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(w.c, b)
	return b, err
}

func (w wire) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return w.frame(b)
}

func (w wire) recv(v any) error {
	b, err := w.read()
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

type hello struct {
	Version int    `json:"version"`
	Device  string `json:"device"`
}

type request struct {
	Op     string   `json:"op"` // index | records | media | done
	Digest string   `json:"digest,omitempty"`
	Keys   []string `json:"keys,omitempty"`
	Names  []string `json:"names,omitempty"`
}

type indexReply struct {
	Same    bool     `json:"same,omitempty"`
	Records []Record `json:"records,omitempty"`
}

type recordsReply struct {
	Records []Record `json:"records,omitempty"`
	More    bool     `json:"more,omitempty"`
}

type fileHeader struct {
	Name string `json:"name"`
	Size int64  `json:"size"` // -1: not here
}

// Stats says what one conversation moved.
type Stats struct {
	Applied int
	Files   int
}

// exchange runs a whole conversation. The side that dialled asks first.
func exchange(ctx context.Context, c net.Conn, st *store, dialled bool) (Stats, error) {
	w := wire{c}
	var h hello
	mine := hello{Version: protocolVersion, Device: st.self}
	if dialled {
		if err := w.send(mine); err != nil {
			return Stats{}, err
		}
		if err := w.recv(&h); err != nil {
			return Stats{}, err
		}
	} else {
		if err := w.recv(&h); err != nil {
			return Stats{}, err
		}
		if err := w.send(mine); err != nil {
			return Stats{}, err
		}
	}
	if h.Version != protocolVersion {
		return Stats{}, ErrVersion
	}
	var stats Stats
	var err error
	if dialled {
		if stats, err = pull(ctx, w, st); err != nil {
			return stats, err
		}
		if err := serve(ctx, w, st); err != nil {
			return stats, err
		}
		return stats, nil
	}
	if err := serve(ctx, w, st); err != nil {
		return stats, err
	}
	return pull(ctx, w, st)
}

// ErrVersion means the two computers run incompatible versions of thynote.
var ErrVersion = errors.New("update thynote on both computers to the same version")

// pull fetches everything the other computer has that this one doesn't.
func pull(ctx context.Context, w wire, st *store) (Stats, error) {
	var stats Stats
	if err := st.scan(ctx); err != nil {
		return stats, err
	}
	recs, err := st.records(ctx)
	if err != nil {
		return stats, err
	}
	if err := w.send(request{Op: "index", Digest: digest(recs)}); err != nil {
		return stats, err
	}
	var idx indexReply
	if err := w.recv(&idx); err != nil {
		return stats, err
	}
	if !idx.Same {
		var want []string
		var settled, foldersGone []Record
		for _, r := range idx.Records {
			v, _, _ := decide(recs[r.Key], r)
			switch {
			case v == take && r.Deleted && strings.HasPrefix(r.Key, kindFolder):
				foldersGone = append(foldersGone, r) // once the notes in them have moved
			case v == mergeOnly, v == take && r.Deleted:
				settled = append(settled, r)
			case v == take:
				want = append(want, r.Key)
			}
		}
		n, err := st.merge(ctx, settled)
		stats.Applied += n
		if err != nil {
			return stats, err
		}
		if len(want) > 0 {
			if err := w.send(request{Op: "records", Keys: want}); err != nil {
				return stats, err
			}
			for {
				var batch recordsReply
				if err := w.recv(&batch); err != nil {
					return stats, err
				}
				for _, r := range batch.Records {
					if hashOf(r.Data) != r.Hash {
						return stats, errors.New("a record arrived damaged")
					}
				}
				n, err := st.merge(ctx, batch.Records)
				stats.Applied += n
				if err != nil {
					return stats, err
				}
				if !batch.More {
					break
				}
			}
		}
		n, err = st.merge(ctx, foldersGone)
		stats.Applied += n
		if err != nil {
			return stats, err
		}
	}
	files, err := pullMedia(ctx, w, st)
	stats.Files = files
	if err != nil {
		return stats, err
	}
	return stats, w.send(request{Op: "done"})
}

func pullMedia(ctx context.Context, w wire, st *store) (int, error) {
	names, err := st.missingMedia(ctx)
	if err != nil || len(names) == 0 {
		return 0, err
	}
	if err := w.send(request{Op: "media", Names: names}); err != nil {
		return 0, err
	}
	got := 0
	for range names {
		var h fileHeader
		if err := w.recv(&h); err != nil {
			return got, err
		}
		if h.Size < 0 {
			continue
		}
		if err := receiveFile(w, st, h); err != nil {
			return got, err
		}
		got++
	}
	return got, nil
}

// receiveFile stores a file; the media store names it by its content, so a
// file that doesn't match its name can't pass for the one that was asked for.
func receiveFile(w wire, st *store, h fileHeader) error {
	pr, pw := io.Pipe()
	type result struct {
		src string
		err error
	}
	done := make(chan result, 1)
	go func() {
		saved, err := st.media.Save(h.Name, pr)
		pr.CloseWithError(err)
		done <- result{saved.Src, err}
	}()
	for {
		b, err := w.read()
		if err != nil {
			pw.CloseWithError(err)
			<-done
			return err
		}
		if len(b) == 0 {
			break
		}
		if _, err := pw.Write(b); err != nil {
			<-done
			return err
		}
	}
	pw.Close()
	res := <-done
	if res.err != nil {
		return res.err
	}
	if path.Base(res.src) != h.Name {
		return errors.New("a file arrived damaged")
	}
	return nil
}

// serve answers the other computer's questions until it says it's done.
func serve(ctx context.Context, w wire, st *store) error {
	for {
		var req request
		if err := w.recv(&req); err != nil {
			return err
		}
		switch req.Op {
		case "done":
			return nil
		case "index":
			if err := serveIndex(ctx, w, st, req); err != nil {
				return err
			}
		case "records":
			if err := serveRecords(ctx, w, st, req.Keys); err != nil {
				return err
			}
		case "media":
			for _, name := range req.Names {
				if err := serveFile(w, st, name); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unknown request %q", req.Op)
		}
	}
}

func serveIndex(ctx context.Context, w wire, st *store, req request) error {
	if err := st.scan(ctx); err != nil {
		return err
	}
	recs, err := st.records(ctx)
	if err != nil {
		return err
	}
	if digest(recs) == req.Digest {
		return w.send(indexReply{Same: true})
	}
	locked, err := lockedNotes(ctx, st.db)
	if err != nil {
		return err
	}
	reply := indexReply{Records: make([]Record, 0, len(recs))}
	for _, r := range recs {
		if r.pending == nil && !locked[noteOf(r.Key)] {
			reply.Records = append(reply.Records, *r)
		}
	}
	return w.send(reply)
}

// contentOf reads records' content for sending. Something edited since the
// last scan is left out: it goes in the next round, with its new version.
func contentOf(ctx context.Context, st *store, recs map[string]*Record, keys []string) ([]Record, error) {
	others, err := st.others(ctx, recs)
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(keys))
	for _, key := range keys {
		r := recs[key]
		if r == nil || r.Deleted || r.pending != nil {
			continue
		}
		data, ok := others[key]
		if strings.HasPrefix(key, kindNote) {
			if data, err = st.payload(ctx, key); err != nil {
				return nil, err
			}
			ok = data != nil
		}
		if !ok || hashOf(data) != r.Hash {
			continue
		}
		c := *r
		c.Data = data
		out = append(out, c)
	}
	return out, nil
}

func serveRecords(ctx context.Context, w wire, st *store, keys []string) error {
	recs, err := st.records(ctx)
	if err != nil {
		return err
	}
	list := make([]Record, 0, len(keys))
	for _, k := range keys {
		if r := recs[k]; r != nil {
			list = append(list, *r)
		}
	}
	sortForApply(list)
	sorted := make([]string, len(list))
	for i, r := range list {
		sorted[i] = r.Key
	}
	all, err := contentOf(ctx, st, recs, sorted)
	if err != nil {
		return err
	}
	var batch []Record
	size := 0
	for _, r := range all {
		if size+len(r.Data) > batchBytes && len(batch) > 0 {
			if err := w.send(recordsReply{Records: batch, More: true}); err != nil {
				return err
			}
			batch, size = nil, 0
		}
		batch = append(batch, r)
		size += len(r.Data)
	}
	return w.send(recordsReply{Records: batch})
}

func serveFile(w wire, st *store, name string) error {
	p, ok := st.media.Path(name)
	var f *os.File
	var fi os.FileInfo
	var err error
	if ok {
		if f, err = os.Open(p); err == nil {
			defer f.Close()
			fi, err = f.Stat()
		}
	}
	if !ok || err != nil {
		return w.send(fileHeader{Name: name, Size: -1})
	}
	if err := w.send(fileHeader{Name: name, Size: fi.Size()}); err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			if err := w.frame(buf[:n]); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return w.frame(nil)
		}
		if err != nil {
			return err
		}
	}
}
