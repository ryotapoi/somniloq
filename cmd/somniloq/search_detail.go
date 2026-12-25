package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/ryotapoi/somniloq/internal/core"
)

type searchDetailJSON = page[core.SearchOccurrence]

func searchDetailCmd(fs *flag.FlagSet, f searchFlags, openDB func() (*core.ReadDB, error), cfg config, out, errOut io.Writer) (int, error) {
	request, err := newSearchRequest(fs, f, cfg, true)
	if err != nil {
		return 2, err
	}
	db, err := openDB()
	if err != nil {
		return 1, err
	}
	defer db.Close()
	var search core.OccurrenceSearch
	code := 0
	err = db.ReadSnapshot(func(snapshot *core.Snapshot) error {
		resolved, c, e := resolveSessionREF(snapshot, *f.session, errOut)
		if c != 0 {
			code = c
			return e
		}
		search, e = snapshot.ReadOccurrenceSearch(resolved, request.filter, request.candidates)
		return e
	})
	if code != 0 {
		return code, err
	}
	if err != nil {
		return 1, err
	}
	items, total := search.Match(request.matcher, *f.all, request.limit, *f.offset)
	page := searchDetailJSON{Items: items, pageMetadata: newPageMetadata(total, len(items), request.limit, *f.offset)}
	if *f.format == "json" {
		err = writeSearchDetailJSON(out, page)
	} else {
		err = writeSearchDetailTSV(out, page)
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}
func writeSearchDetailTSV(out io.Writer, page searchDetailJSON) error {
	if err := writePageTSVHeader(out, page.pageMetadata, "ref\tmessageNumber\toccurrenceNumber\trole\ttimestamp\tstartByte\tendByte\tpatternIndexes\tmatchText\tlineText"); err != nil {
		return err
	}
	for _, m := range page.Items {
		indexes, err := json.Marshal(m.PatternIndexes)
		if err != nil {
			return err
		}
		fields := []string{showTSVString(m.REF), strconv.Itoa(m.MessageNumber), strconv.Itoa(m.OccurrenceNumber), showTSVString(m.Role), showTSVNullable(m.Timestamp), strconv.Itoa(m.StartByte), strconv.Itoa(m.EndByte), string(indexes), showTSVString(m.MatchText), showTSVString(m.LineText)}
		if _, err = fmt.Fprintln(out, strings.Join(fields, "\t")); err != nil {
			return err
		}
	}
	return nil
}
