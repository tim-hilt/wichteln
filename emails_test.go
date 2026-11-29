package main

import (
	"strings"
	"testing"
)

func TestEmailRendersEveryLabelledLinkInTextAndHTML(t *testing.T) {
	m := &fakeMailer{}
	a := &app{mailer: m}
	view := mailView{T: catalog["en"], Intro: "Hi", Links: []mailLink{
		{"Session link", "http://x.test/session/s"},
		{"Join link", "http://x.test/join/j"},
	}}
	if err := a.send(Participant{Name: "Anna", Email: "a@x.de"}, "Subj", view); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Session link", "http://x.test/session/s", "Join link", "http://x.test/join/j"} {
		if !strings.Contains(m.sent[0].body, want) {
			t.Errorf("text missing %q:\n%s", want, m.sent[0].body)
		}
		if !strings.Contains(m.sent[0].html, want) {
			t.Errorf("html missing %q:\n%s", want, m.sent[0].html)
		}
	}
}

func TestEmailWithoutLinksHasNoLinkSection(t *testing.T) {
	m := &fakeMailer{}
	a := &app{mailer: m}
	if err := a.send(Participant{Name: "Anna", Email: "a@x.de"}, "Subj", mailView{T: catalog["en"], Intro: "Hi"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.sent[0].html, "<a ") {
		t.Errorf("unexpected link:\n%s", m.sent[0].html)
	}
}

func TestEmailIntroKeepsParagraphs(t *testing.T) {
	m := &fakeMailer{}
	a := &app{mailer: m}
	if err := a.send(Participant{Name: "Anna", Email: "a@x.de"}, "Subj", mailView{T: catalog["en"], Intro: "One.\n\nTwo."}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.sent[0].body, "One.\n\nTwo.") {
		t.Errorf("text lost paragraphs:\n%s", m.sent[0].body)
	}
	if !strings.Contains(m.sent[0].html, ">One.</p>") || !strings.Contains(m.sent[0].html, ">Two.</p>") {
		t.Errorf("html paragraphs missing:\n%s", m.sent[0].html)
	}
}

// A long unbroken Wish (e.g. a shop URL) must wrap inside the box; otherwise
// mail clients lay out the email at the URL's width and shrink it to fit.
func TestEmailWishWrapsLongWords(t *testing.T) {
	m := &fakeMailer{}
	a := &app{mailer: m}
	wish := "https://shop.test/" + strings.Repeat("x", 300)
	if err := a.send(Participant{Name: "Anna", Email: "a@x.de"}, "Subj", mailView{T: catalog["en"], Intro: "Hi", Wish: wish}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.sent[0].html, "word-break:break-word;\">"+wish) {
		t.Errorf("wish box does not wrap long words:\n%s", m.sent[0].html)
	}
}
