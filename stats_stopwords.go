package main

import (
	"slices"
	"strings"
)

// Filter the displayed leaderboard, not collection: historical counters and
// dictionary IDs stay intact, and every period benefits immediately. Match
// whole spellings rather than stems or word lengths to preserve short content
// words and avoid stem collisions (for example, "потом" and "пот").
var statsWordsStopList = func() []string {
	words := strings.Fields(`
		и а но да или либо зато однако также тоже причем причём притом
		чтобы чтоб потому поэтому оттого затем итак поскольку ибо если ежели когда пока хотя пусть пускай
		словно будто как нежели чем

		я меня мне мной мною мы нас нам нами ты тебя тебе тобой тобою вы вас вам вами
		он его ему им нем нём ним него она ее её ей ею нее неё ней оно они их ими них ними нему нею
		себя себе собой собою
		свой своя свое своё свои своего своей своих своему своим своими своем своём свою своею
		мой моя мое моё мои моего моей моих моему моим моими моем моём мою моею
		твой твоя твое твоё твои твоего твоей твоих твоему твоим твоими твоем твоём твою твоею
		наш наша наше наши нашего нашей наших нашему нашим нашими нашем нашу нашею
		ваш ваша ваше ваши вашего вашей ваших вашему вашим вашими вашем вашу вашею
		этот эта это эти этого этой этих этому этим этими этом эту этою
		тот та то те того той тех тому тем теми том ту тою
		такой такая такое такие такого таких такому таким такими таком такую такою
		кто кого кому кем ком что чего чему чем чём
		никто никого никому никем ничто ничего ничему ничем
		никакой никакая никакое никакие никакого никаких никакому никаким никакими никаком никакую никакою
		все всё весь вся всех всего всему всем всеми всю всею
		всякий всякая всякое всякие всякого всякой всяких всякому всяким всякими всяком всякую всякою
		который которая которое которые которого которой которых которому которым которыми котором которую которою
		чей чья чье чьё чьи чьего чьей чьих чьему чьим чьими чьем чьём чью чьею
		иной иная иное иные иного иных иному иным иными ином иную иною
		другой другая другое другие другого других другому другим другими другом другую другою
		какой какая какое какие какого каких какому каким какими каком какую какою

		сам сама само сами самого самой самих самому самим самими самом саму самою
		самый самая самое самые самого самой самых самому самым самыми самом самую самою
		ничей ничья ничье ничьё ничьи ничьего ничьей ничьих ничьему ничьим ничьими ничьем ничьём ничью
		некоторый некоторая некоторое некоторые некоторого некоторой некоторых некоторому некоторым некоторыми некотором некоторую
		некто нечто некого некому некем нечего нечему нечем

		не ни нет бы б же ж ли ль ведь вот вон ну уж уже еще ещё лишь только даже хоть
		в во на над надо под по о об обо от ото до из изо у к ко с со за
		для без безо при про через между среди возле около после перед передо
		ради кроме помимо сквозь вдоль вокруг вместо внутри вне насчет насчёт из-за из-под
		где куда откуда здесь тут там туда сюда тогда сейчас потом нигде никуда ниоткуда никогда
		все-таки всё-таки
		так почему зачем насколько сколько столько очень слишком совсем почти
		более менее наиболее наименее просто вообще конечно наверное вроде разве вряд
		был была было были быть есть буду будешь будет будем будете будут
		можно нельзя нужно

		a an the and or but nor so yet for if because as than that which who whom whose
		when where why how while until unless although though whether since
		i me my mine myself we us our ours ourselves you your yours yourself yourselves
		he him his himself she her hers herself it its itself they them their theirs themselves
		this these those there here what whatever whoever each every either neither
		all any anybody anyone anything both some somebody someone something
		no nobody none nothing other others such
		at by in into on onto of off to from with without about above below under over
		between among through during before after against around out up down
		am is are was were be been being do does did have has had having
		can could may might must shall should will would not only also just very too
		more most much many few less least then now already still again
		it's that's there's here's what's who's i'm i've i'll i'd you're you've you'll you'd
		he's he'll he'd she's she'll she'd we're we've we'll we'd they're they've they'll they'd
		isn't aren't wasn't weren't don't doesn't didn't haven't hasn't hadn't
		can't couldn't won't wouldn't shouldn't mustn't let's
	`)
	// Indefinite pronouns retain their hyphens in the existing dictionary.
	for _, base := range strings.Fields(`кто кого кому кем что чего чему чем
		какой какая какое какие какого какой каких какому каким какими каком какую какою
		чей чья чье чьё чьи чьего чьей чьих чьему чьим чьими чьем чьём чью чьею
		который которая которое которые которого которой которых которому которым которыми котором которую которою
		где куда откуда когда как почему зачем сколько`) {
		for _, suffix := range []string{"-то", "-нибудь", "-либо"} {
			words = append(words, base+suffix)
		}
		words = append(words, "кое-"+base)
	}
	slices.Sort(words)
	return slices.Compact(words)
}()
