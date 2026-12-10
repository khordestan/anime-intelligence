package catalog

import (
	"strings"
	"unicode"
)

// Persian catalog questions use bounded phrase matching. These rules select
// established public evidence fields, not content, advice or availability.
// The boolean identifies a count that must not fall back to the title total.
func selectPersianAnalysisFields(question string, releaseScoped bool) ([]string, bool) {
	if strings.IndexFunc(question, func(r rune) bool { return unicode.Is(unicode.Arabic, r) && unicode.IsLetter(r) }) < 0 {
		return nil, false
	}
	q := normalizePersianAnalysisQuestion(question)
	has := func(phrases ...string) bool {
		return hasPersianPhrase(q, phrases...)
	}

	asksEpisode := has("قسمت", "اپیزود")
	asksTime := has("کی", "چه موقع", "چه زمانی", "چه روزی")
	airsNext := has("برنامه پخش", "پخش بعدی", "تاریخ پخش بعدی") || asksTime &&
		(has("پخش می شه", "پخش میشه", "پخش می شود", "منتشر می شه", "منتشر میشه", "منتشر می شود") ||
			(asksEpisode || has("فصل") || releaseScoped) && has("میاد", "می اد", "می آید", "میاید", "شروع می شه", "شروع میشه", "شروع می شود"))
	titleYear := !releaseScoped && has("چه سالی", "کدوم سال", "سال شروع پخش", "سال انتشار", "مال کدوم ساله")
	confirmedDay := has("تاریخ قطعی انتشار", "تاریخ تایید شده انتشار", "تاریخ تاییدشده انتشار",
		"تاریخ انتشار تایید شده", "تاریخ انتشار تاییدشده", "تاریخ قطعی پخش") ||
		!titleYear && (asksEpisode || releaseScoped) && asksTime &&
			has("منتشر شد", "پخش شد", "منتشر شده", "پخش شده", "اومد", "اومده", "آمد", "آمده")

	// The catalog total is a property of the installment. The number
	// already aired, remaining or available on a specific track is a
	// different, unsupported aggregate.
	unsupportedCount := false
	for _, clause := range strings.Split(strings.TrimSpace(q), " و ") {
		clause = " " + strings.TrimSpace(clause) + " "
		if hasPersianEpisodeQuantity(clause) && hasPersianPhrase(clause,
			"تا الان", "تا حالا", "تا امروز", "تاکنون", "تا کنون",
			"پخش شده", "پخششده", "پخش شدن", "پخش شد",
			"منتشر شده", "منتشرشده", "منتشر شدن", "منتشر شد", "اومده", "آمده",
			"باقی مونده", "باقی مانده", "مونده", "مانده", "قراره پخش", "قراره چند", "قرار است پخش",
			"دوبله", "دوبلش", "زیرنویس", "زیرنویسدار", "بدون زیرنویس") {
			unsupportedCount = true
			break
		}
	}
	explicitTotal := hasPersianExplicitEpisodeQuantity(q)
	total := !unsupportedCount && (explicitTotal || !airsNext && !confirmedDay && hasPersianEpisodeQuantity(q))

	continuity := has("پیش درآمد", "پیشدرآمد", "دنباله", "ادامه مستقیم") &&
		!has("تماشا کنم", "ببینم", "لو می دهد", "لو می ده", "لو میده", "آخر داستان", "پایان داستان")
	topics := map[string]bool{
		"mediaType":    has("فیلمه یا سریال", "فیلمه یا سریاله", "فیلم یا سریال", "فیلم یا سریاله", "سینماییه یا سریال", "فرمت انتشار", "قالب انتشار"),
		"releaseYear":  titleYear,
		"episodeCount": total,
		"status":       has("وضعیت پخش", "وضعیت پخشش", "وضعیت فعلی پخشش", "پخشش تموم شده", "پخش هنوز ادامه", "پخشش هنوز ادامه"),
		"genres":       has("ژانر", "ژانرش", "ژانرها", "ژانرهای"),
		"studios": has("استودیو", "استودیوی", "استودیوهای") &&
			!has("استودیو دوبله", "استودیوی دوبله", "استودیوی صداگذاری"),
		// NativeTitle has no language tag. It is not necessarily Japanese.
		"nativeTitle": has("اسم اصلی انیمه", "اسم اصلی این انیمه", "اسم اصلی اثر", "اسم اصلی این اثر",
			"نام اصلی انیمه", "نام اصلی این انیمه", "نام اصلی اثر", "نام اصلی این اثر",
			"عنوان اصلی", "عنوان بومی", "اسم بومی", "نام بومی") && !has("ژاپنی"),
		"season":            has("فصل سال", "ربع سال", "فصل پخش"),
		"installment":       has("شماره فصل", "شماره بخش", "فصل چندمه", "بخش چندمه"),
		"demographics":      has("مخاطب هدف", "گروه مخاطب", "گروه مخاطبان"),
		"staffCredits":      has("کارگردان", "کارگردانش", "نویسنده", "نویسنده اش"),
		"curatedFeatures":   has("ویژگی های بررسی شده", "ویژگی های تایید شده", "ویژگی های تاییدشده"),
		"confirmedReleases": confirmedDay,
		"upcomingSchedule":  airsNext,
		"continuity":        continuity,
	}
	var selected []string
	for _, field := range analysisFields {
		if topics[field.key] {
			selected = append(selected, field.key)
		}
	}
	return selected, unsupportedCount
}

func hasPersianExplicitEpisodeQuantity(padded string) bool {
	return hasPersianPhrase(padded, "تعداد قسمت", "تعداد اپیزود", "تعداد کل قسمت", "تعداد کل اپیزود",
		"تعداد قسمتهای", "تعداد اپیزودهای", "تعداد کل قسمتهای", "تعداد کل اپیزودهای",
		"چند قسمته", "چند اپیزوده")
}

func hasPersianEpisodeQuantity(padded string) bool {
	return hasPersianExplicitEpisodeQuantity(padded) ||
		hasPersianPhrase(padded, "چند قسمت", "چند اپیزود", "چند تا قسمت", "چند تا اپیزود", "چندتا قسمت", "چندتا اپیزود")
}

func hasPersianPhrase(padded string, phrases ...string) bool {
	for _, phrase := range phrases {
		if strings.Contains(padded, " "+phrase+" ") {
			return true
		}
	}
	return false
}

func normalizePersianAnalysisQuestion(question string) string {
	return normalizeAnalysisQuestion(question, false)
}

func normalizeAnalysisQuestion(question string, keepDigits bool) string {
	return " " + strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch r {
		case 'ي', 'ى':
			return 'ی'
		case 'ك':
			return 'ک'
		case 'أ', 'إ', 'ٱ':
			return 'ا'
		case '\u0640':
			return -1
		}
		if unicode.IsMark(r) {
			return -1
		}
		if unicode.IsLetter(r) || keepDigits && unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, question)), " ") + " "
}
