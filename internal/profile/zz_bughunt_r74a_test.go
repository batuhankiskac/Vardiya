package profile

import "testing"

// Round 74, reviewer A. Wrong yes: the second verb was not the user's work.

// Words in -ly, -ing and -ed count as an adverb or participle of the speaker, but here
// they are the person or the department that did it.
func TestR74ANameThatLooksLikeAnAdverb(t *testing.T) {
	r73aRun(t, []r73aCase{
		{r73aWrite, "Yes, I wrote it and Emily maintained it.", false}, // right at cd432fe
		{r73aWrite, "Yes, I wrote it and Fred maintained it.", false},  // right at cd432fe
		{r73aWrite, "Yes, I wrote it and marketing maintained it.", false},
		{r73aWrite, "Yes, I wrote it and engineering maintained it.", false},
		// controls
		{r73aWrite, "Yes, I wrote it and Ali maintained it.", false},
		{r73aWrite, "Yes, I wrote it and regularly maintained it.", true},
		{r73aWrite, "Yes, I wrote it and still maintained it.", true},
	})
}

// "asked Ali to maintain it": the person between the user's verb and "to" does the work.
func TestR74AAskedSomebodyToDoIt(t *testing.T) {
	r73aRun(t, []r73aCase{
		{r73aWrite, "Yes, I wrote it and asked Ali to maintain it.", false},         // right at cd432fe
		{r73aWrite, "Yes, I wrote it and trained people to maintain it.", false},    // right at cd432fe
		{r73aWrite, "Yes, I wrote it, always maintained by the phone team.", false}, // right at cd432fe
		{r73aWrite, "Yes, I wrote it and she told me who maintained it.", false},    // wrong at cd432fe too
		{r73aWrite, "Yes, I wrote it and refused to maintain it.", false},           // wrong at cd432fe too
		// controls
		{r73aWrite, "Yes, I wrote it, later maintained by the sales team.", false},
		{r73aWrite, "Yes, I wrote it and maintained it by phone.", true},
		{r73aWrite, "Yes, I wrote it and used to maintain it.", true},
		{r73aWrite, "Yes, I wrote it and she asked me to maintain it.", true},
	})
}

// Turkish: a causative ("had it edited"), and "-ip" or "-erek" of another person before a
// third verb of the user. All wrong at cd432fe too.
func TestR74ATurkishSomebodyElseDidIt(t *testing.T) {
	r73aRun(t, []r73aCase{
		{r73aHazir, "Evet, hazırladım ve düzenlettim.", false},
		{r73aHazir, "Evet, hazırladım, müdürüm düzenleyerek onayladıktan sonra sundum.", false},
		{r73aHazir, "Evet, hazırladım, Ayşe'nin düzenleyip verdiği raporu sundum.", false},
		// controls
		{r73aHazir, "Evet, hazırladım, müdürüm düzenleyerek onayladı.", false},
		{r73aHazir, "Evet, hazırladım ve düzenledim.", true},
		{r73aHazir, "Evet, hazırlayıp düzenledim.", true},
		{r73aHazir, "Evet, hazırladım, düzenleyerek sundum.", true},
	})
}
