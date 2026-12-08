package catalog

import (
	"strings"
	"unicode"
)

// Persian catalog questions use bounded phrase matching. These rules select
// established public evidence fields, not content, advice or availability.
func selectPersianAnalysisFields(question string, releaseScoped bool) []string {
	if strings.IndexFunc(question, func(r rune) bool { return unicode.Is(unicode.Arabic, r) && unicode.IsLetter(r) }) < 0 {
		return nil
	}
	q := " " + strings.Join(strings.Fields(strings.Map(func(r rune) rune {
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
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, question)), " ") + " "
	has := func(phrases ...string) bool {
		for _, phrase := range phrases {
			if strings.Contains(q, " "+phrase+" ") {
				return true
			}
		}
		return false
	}

	asksEpisode := has("قسمت", "اپیزود")
	asksTime := has("کی", "چه موقع", "چه زمانی", "چه روزی")
	airsNext := has("برنامه پخش", "پخش بعدی", "تاریخ پخش بعدی") || asksTime &&
		has("پخش می شه", "پخش میشه", "پخش می شود", "منتشر می شه", "منتشر میشه", "منتشر می شود")
	titleYear := !releaseScoped && has("چه سالی", "کدوم سال", "سال شروع پخش", "سال انتشار")
	confirmedDay := has("تاریخ قطعی انتشار", "تاریخ تایید شده انتشار", "تاریخ تاییدشده انتشار",
		"تاریخ انتشار تایید شده", "تاریخ انتشار تاییدشده", "تاریخ قطعی پخش") ||
		!titleYear && (asksEpisode || releaseScoped) && asksTime &&
			has("منتشر شد", "پخش شد", "منتشر شده", "پخش شده")

	total := has("تعداد قسمت", "تعداد اپیزود", "تعداد کل قسمت", "تعداد کل اپیزود", "چند قسمته", "چند اپیزوده") ||
		!airsNext && !confirmedDay && has("چند قسمت", "چند اپیزود")
	continuity := has("پیش درآمد", "پیشدرآمد", "دنباله", "ادامه مستقیم") &&
		!has("تماشا کنم", "ببینم", "لو می دهد", "لو می ده", "لو میده", "آخر داستان", "پایان داستان")
	fields := map[string]bool{
		"mediaType":    has("فیلمه یا سریال", "فیلم یا سریال", "سینماییه یا سریال", "فرمت انتشار", "قالب انتشار"),
		"releaseYear":  titleYear,
		"episodeCount": total,
		"status":       has("وضعیت پخش", "وضعیت فعلی پخشش", "پخشش تموم شده", "پخش هنوز ادامه"),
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
		if fields[field.key] {
			selected = append(selected, field.key)
		}
	}
	return selected
}
