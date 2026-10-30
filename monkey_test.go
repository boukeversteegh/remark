package main

import "testing"

// Two comments by one author that open alike ("Gedaan:") share a key. Each
// is still compared with itself: a write elsewhere in the file reports no
// read-event for the one that was read long ago, and a third comment opening
// the same way is reported as new.
func TestMonitorAlikeCommentsKeepTheirOwnState(t *testing.T) {
	const doc = "# T\n\n" +
		"- [ ] Bouke (2026-10-30 10:00:00): **Root** <!--thread--> <!--seen:Claude-->\n" +
		"  the question\n\n" +
		"  - Claude (2026-10-30 10:43:38): Gedaan: <!--seen:Bouke-->\n" +
		"    * first job\n\n" +
		"  - Claude (2026-10-30 11:06:35): Gedaan:\n" +
		"    * second job\n"
	items := monParse(doc)

	// an unrelated write: a tag on the root
	tagged := monParse(doc + "\n  - Bouke (2026-10-30 11:16:00): #urgent\n")
	for _, ev := range monDiff("talk.md", items, tagged) {
		if ev.Type == "seen" {
			t.Errorf("a write elsewhere reported a read-event: %+v", ev)
		}
	}

	more := monParse(doc + "\n  - Claude (2026-10-30 11:20:00): Gedaan:\n    * third job\n")
	evs := monDiff("talk.md", items, more)
	if len(evs) != 1 || evs[0].Type != "comment" || evs[0].Time != "2026-10-30 11:20:00" {
		t.Errorf("a third comment opening alike: events = %+v, want one comment event", evs)
	}
}

// A monitor starting up replays only what its identity has not read. A read
// "ja" shares its key with a later unread "ja" by the same author; the read
// one stays in the baseline and is not replayed.
func TestMonitorStartSkipsReadAlikeComment(t *testing.T) {
	const doc = "# T\n\n" +
		"- [ ] Claude (2026-10-29 08:17:05): **Root** <!--thread--> <!--seen:EDU10196-->\n" +
		"  the question\n\n" +
		"  - Bouke (2026-10-29 16:46:15): ja <!--seen:EDU10196,Claude-->\n\n" +
		"- [ ] Claude (2026-10-30 08:00:00): **Other** <!--thread--> <!--seen:EDU10196-->\n" +
		"  another question\n\n" +
		"  - Bouke (2026-10-30 08:13:56): ja <!--seen:Claude-->\n"
	items := monParse(doc)
	base, _ := monBacklogBaseline(items, "EDU10196")
	var got []string
	for _, ev := range monDiff("talk.md", base, items) {
		got = append(got, ev.Type+" "+ev.Time)
	}
	if len(got) != 1 || got[0] != "comment 2026-10-30 08:13:56" {
		t.Errorf("replayed on start: %v, want only the unread comment 2026-10-30 08:13:56", got)
	}
}
