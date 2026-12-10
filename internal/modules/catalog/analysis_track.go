package catalog

// A typed track selection is the only way to narrow release evidence. Common
// track-qualified release questions can require it, but never set it. Without
// a matching selection, general dates, plans and other tracks are not answers
// to the requested dub/subtitle question.
func releaseQuestionNeedsTrackSelection(question, selected string) bool {
	q := normalizeAnalysisQuestion(question, true)
	if !hasPersianPhrase(q,
		"air", "aired", "airs", "airing", "airdate", "release", "released", "releases", "releasing",
		"premiere", "premiered", "premieres", "schedule", "scheduled", "come out", "came out",
		"پخش", "انتشار", "منتشر") {
		return false
	}
	dub := hasPersianPhrase(q, "dub", "dubs", "dubbed", "دوبله")
	sub := hasPersianPhrase(q, "sub", "subs", "subbed", "subtitled", "subtitle", "subtitles", "زیرنویس", "زیر نویس")
	if !dub && !sub {
		return false
	}
	if dub && sub || hasPersianPhrase(q,
		"no dub", "not dubbed", "without dub", "without a dub",
		"no sub", "no subs", "no subtitles", "not subbed", "not subtitled",
		"without subs", "without subtitles", "بدون دوبله", "بدون زیرنویس", "بدون زیر نویس") {
		return true
	}
	return (dub && selected != "DUB") || (sub && selected != "SUB")
}
