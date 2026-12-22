package guard

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// object is the part of a commit or annotated tag that the rules look at.
type object struct {
	id        string
	kind      string
	author    string // email
	committer string // email, or the tagger of a tag
	target    string // the object an annotated tag points to
	signed    bool
}

// readObjects reads many objects with a single Git process. Replace refs are
// ignored, because a push sends the original objects.
func (r Repo) readObjects(ctx context.Context, ids []string) ([]object, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	out, err := r.run(ctx, strings.NewReader(strings.Join(ids, "\n")+"\n"), "--no-replace-objects", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	reader := bufio.NewReader(bytes.NewReader(out))
	objects := make([]object, 0, len(ids))
	for range ids {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("reading objects: %w", err)
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("cannot read object: %s", strings.TrimSpace(line))
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("reading objects: %w", err)
		}
		body := make([]byte, size+1) // content plus a newline
		if _, err := io.ReadFull(reader, body); err != nil {
			return nil, fmt.Errorf("reading objects: %w", err)
		}
		objects = append(objects, parseObject(fields[0], fields[1], string(body[:size])))
	}
	return objects, nil
}

func parseObject(id, kind, body string) object {
	o := object{id: id, kind: kind}
	header, _, _ := strings.Cut(body, "\n\n")
	for _, line := range strings.Split(header, "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "author":
			o.author = emailOf(value)
		case "committer", "tagger":
			o.committer = emailOf(value)
		case "object":
			o.target = value
		case "gpgsig", "gpgsig-sha256":
			o.signed = true
		}
	}
	return o
}

func emailOf(ident string) string {
	open, end := strings.LastIndex(ident, "<"), strings.LastIndex(ident, ">")
	if open < 0 || end < open {
		return ""
	}
	return ident[open+1 : end]
}
