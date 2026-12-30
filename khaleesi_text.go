package main

import (
	"regexp"
	"strings"
	"unicode"
)

var khaleesiRussian = regexp.MustCompile("[А-Яа-яЁё]+")

var khaleesiShort = map[string]string{
	"что": "стё", "чтобы": "штоби", "со": "со", "нет": "нит",
}

var khaleesiPrefixes = map[string]string{
	"холо": "хойо",
}

var khaleesiEndings = map[string]string{
	"сток": "сток", "анный": "ани", "ной": "нёй", "тся": "ться", "те": "ти",
	"ешь": "ешь", "от": "оть", "ерг": "ерк", "ад": "ят", "улок": "улёк",
	"ишь": "ишь", "ришь": "ишь", "оришь": "оишь",
}

var khaleesiSounds = map[string]string{
	// Resolve overlaps before shorter sounds swallow part of the next syllable.
	"ельз": "из", "пере": "пее", "чере": "тере", "еря": "ея", "ерё": "её", "тре": "тре",
	"чего": "тево", "ного": "ного", "етом": "етом", "зра": "зья",
	"аря": "яря", "дку": "дкю", "зск": "ск", "шку": "ску", "жа": "зя", "шу": "сю",
	"трой": "тёй", "брон": "бён",
	"нутр": "нуть", "арна": "яйна", "арн": "яйн", "пел": "пил", "иль": "ий",
	"пёр": "пёй", "ёр": "ёй", "ерь": "ей", "арь": "ай", "зле": "зье", "зон": "зён",
	"трё": "тьё", "чн": "тьн", "ле": "ье", "сши": "сси", "фро": "фьё", "вка": "фькя",
	"кра": "кья", "лась": "ясь", "бота": "бётя", "чала": "тяла",
	"нап": "нап", "соо": "соо",
	"бро": "бьё", "про": "пьё", "пре": "пье", "при": "пьи", "пра": "пья", "пря": "пья",
	"фра": "фья", "тра": "тья", "тро": "тьё", "гро": "гё", "нра": "нья", "орь": "ёй",
	"ори": "ои", "лся": "лься", "тч": "т", "дк": "тк", "нци": "ньци", "льш": "льс",
	"рь": "й", "ри": "и", "ре": "е", "ря": "я", "ра": "я", "ро": "ё", "ру": "ю",
	"ры": "и", "ор": "ой", "ар": "ай", "ер": "ей", "рт": "йт",
	"чем": "тим", "ча": "тя", "чу": "тю", "че": "те", "чи": "ти", "чё": "тё",
	"ца": "тя", "цц": "тс", "щу": "щю", "шту": "штю", "щ": "с", "ш": "с", "ж": "з",
	"его": "ево", "ого": "ово", "со": "сё", "то": "тё", "ъ": "ь", "ъе": "ье",
}

func khaleesiText(text string) string {
	return khaleesiRussian.ReplaceAllStringFunc(text, func(word string) string {
		lower := strings.ToLower(word)
		result, ok := khaleesiShort[lower]
		if !ok {
			result = khaleesiPronounce([]rune(lower))
		}
		switch {
		case word == lower:
			return result
		case word == strings.ToUpper(word):
			return strings.ToUpper(result)
		default:
			r := []rune(result)
			if unicode.IsUpper([]rune(word)[0]) {
				r[0] = unicode.ToUpper(r[0])
			}
			return string(r)
		}
	})
}

// Consume only original letters. A replacement is never scanned again.
func khaleesiPronounce(word []rune) string {
	var out strings.Builder
	for i := 0; i < len(word); {
		if sound, n := khaleesiMatch(word, i); n > 0 {
			out.WriteString(sound)
			i += n
			continue
		}
		ch := word[i]
		if i > 0 && strings.ContainsRune("бвдзклмнпстфх", word[i-1]) {
			switch ch {
			case 'а':
				ch = 'я'
			case 'у':
				ch = 'ю'
			case 'ы':
				ch = 'и'
			}
		}
		out.WriteRune(ch)
		i++
	}
	return out.String()
}

func khaleesiMatch(word []rune, i int) (string, int) {
	for n := min(5, len(word)-i); n > 0; n-- {
		part := string(word[i : i+n])
		if i == 0 {
			if s, ok := khaleesiPrefixes[part]; ok {
				return s, n
			}
		}
		if i+n == len(word) {
			if s, ok := khaleesiEndings[part]; ok {
				return s, n
			}
		}
		// Distinguish the noun suffix -ость from the adverb ending -о.
		if part == "гро" && len(word) >= 4 && string(word[len(word)-4:]) == "ость" {
			return "гьё", n
		}
		if part == "ар" && i > 0 && word[i-1] == 'к' {
			return "яй", n
		}
		if s, ok := khaleesiSounds[part]; ok {
			return s, n
		}
	}
	return "", 0
}
