package command

import (
	"fmt"
	"strings"

	"hackos/internal/model"
	"hackos/internal/store"
)

// Every reply text lives here, in three forms: English, Hindi in Roman
// script (screen) and Hindi in Devanagari (speech). Each template returns
// a function of the form so writer.reply can call it for screen and speech.

func tStock(p store.Product) func(form) string {
	return func(f form) string {
		n := name(p, f)
		if p.Stock == 0 {
			return pick(f, n+" is out of stock.", n+" khatam hai.", n+" खत्म है।")
		}
		a := amount(p.Stock, p.Unit, f)
		return pick(f,
			fmt.Sprintf("%s: %s in stock.", n, a),
			fmt.Sprintf("%s %s hai.", n, a),
			fmt.Sprintf("%s %s है।", n, a))
	}
}

func tEnough(p store.Product, want int64) func(form) string {
	return func(f form) string {
		n, a := name(p, f), amount(p.Stock, p.Unit, f)
		if p.Stock >= want {
			return pick(f,
				fmt.Sprintf("Yes, %s: %s in stock.", n, a),
				fmt.Sprintf("Haan, %s %s hai.", n, a),
				fmt.Sprintf("हाँ, %s %s है।", n, a))
		}
		if p.Stock == 0 {
			return tStock(p)(f)
		}
		return pick(f,
			fmt.Sprintf("No, only %s of %s left.", a, n),
			fmt.Sprintf("Nahi, %s sirf %s hai.", n, a),
			fmt.Sprintf("नहीं, %s सिर्फ %s है।", n, a))
	}
}

func tPrice(p store.Product) func(form) string {
	return func(f form) string {
		n, pr, u := name(p, f), price(p.PricePaise, f), unitWord(p.Unit, false, f)
		return pick(f,
			fmt.Sprintf("%s costs %s per %s.", n, pr, u),
			fmt.Sprintf("%s %s per %s hai.", n, pr, u),
			fmt.Sprintf("%s %s प्रति %s है।", n, pr, u))
	}
}

func tLowStock(low []store.Product) func(form) string {
	return func(f form) string {
		if len(low) == 0 {
			return pick(f,
				"Nothing is running low.",
				"Sab theek hai, kuch bhi kam nahi hai.",
				"सब ठीक है, कुछ भी कम नहीं है।")
		}
		parts := make([]string, len(low))
		for i, p := range low {
			parts[i] = fmt.Sprintf("%s (%s)", name(p, f), amount(p.Stock, p.Unit, f))
			if f == formHindiSpeech {
				parts[i] = fmt.Sprintf("%s %s", name(p, f), amount(p.Stock, p.Unit, f))
			}
		}
		list := strings.Join(parts, ", ")
		return pick(f,
			"Running low: "+list+".",
			"Ye khatam hone wale hain: "+list+".",
			"ये खत्म होने वाले हैं: "+list+"।")
	}
}

// change is one product in a proposed or applied stock change.
type change struct {
	product store.Product // Stock is the value before the change
	qty     int64         // base units, always positive
	after   int64
}

func tConfirm(kind model.MovementKind, changes []change) func(form) string {
	return func(f form) string {
		lines := make([]string, len(changes))
		for i, c := range changes {
			n, q := name(c.product, f), amount(c.qty, c.product.Unit, f)
			before, after := number(c.product.Stock, c.product.Unit), amount(c.after, c.product.Unit, f)
			if kind == model.MoveSale {
				lines[i] = pick(f,
					fmt.Sprintf("Sold %s of %s. Stock goes from %s to %s.", q, n, before, after),
					fmt.Sprintf("%s %s bik gaye. Stock %s se %s ho jayega.", q, n, before, after),
					fmt.Sprintf("%s %s बिक गए। स्टॉक %s से %s हो जाएगा।", q, n, before, after))
			} else {
				lines[i] = pick(f,
					fmt.Sprintf("Received %s of %s. Stock goes from %s to %s.", q, n, before, after),
					fmt.Sprintf("%s %s aaya. Stock %s se %s ho jayega.", q, n, before, after),
					fmt.Sprintf("%s %s आया। स्टॉक %s से %s हो जाएगा।", q, n, before, after))
			}
		}
		return strings.Join(lines, " ") + pick(f, " Is that right?", " Sahi hai?", " सही है?")
	}
}

func tDone(kind model.MovementKind, applied []store.Applied) func(form) string {
	return func(f form) string {
		lines := make([]string, len(applied))
		for i, a := range applied {
			n, left := name(a.Product, f), amount(a.Product.Stock, a.Product.Unit, f)
			if kind == model.MoveSale {
				lines[i] = pick(f,
					fmt.Sprintf("%s of %s left.", left, n),
					fmt.Sprintf("%s ab %s bache hain.", n, left),
					fmt.Sprintf("%s अब %s बचे हैं।", n, left))
			} else {
				lines[i] = pick(f,
					fmt.Sprintf("%s is now %s.", n, left),
					fmt.Sprintf("%s ab %s hai.", n, left),
					fmt.Sprintf("%s अब %s है।", n, left))
			}
		}
		return pick(f, "Done. ", "Ho gaya. ", "हो गया। ") + strings.Join(lines, " ")
	}
}

func tCancelled() func(form) string {
	return func(f form) string {
		return pick(f, "OK, nothing was changed.", "Theek hai, kuch nahi badla.", "ठीक है, कुछ नहीं बदला।")
	}
}

func tNotUnderstood() func(form) string {
	return func(f form) string {
		return pick(f,
			`Sorry, I didn't understand. Try something like "Sold 5 packets of Parle-G".`,
			`Maaf kijiye, samajh nahi aaya. Aise boliye: "Paanch packet Parle-G bik gaye".`,
			"माफ़ कीजिए, समझ नहीं आया। फिर से बोलिए।")
	}
}

func tUnsure() func(form) string {
	return func(f form) string {
		return pick(f,
			"I'm not sure I understood that. Nothing was changed. Please say it again.",
			"Pakka samajh nahi aaya, isliye stock nahi badla. Phir se boliye.",
			"पक्का समझ नहीं आया, इसलिए स्टॉक नहीं बदला। फिर से बोलिए।")
	}
}

func tNotFound(text string) func(form) string {
	return func(f form) string {
		return pick(f,
			fmt.Sprintf(`Couldn't find "%s" in the shop's list.`, text),
			fmt.Sprintf(`"%s" dukaan ki list mein nahi mila.`, text),
			fmt.Sprintf("%s दुकान की लिस्ट में नहीं मिला।", text))
	}
}

func tAmbiguous(text string, options []store.Product) func(form) string {
	return func(f form) string {
		names := make([]string, len(options))
		for i, p := range options {
			names[i] = name(p, f)
		}
		list := orList(names, f)
		return pick(f,
			fmt.Sprintf(`Which "%s"? %s.`, text, list),
			fmt.Sprintf(`"%s" mein kaunsa? %s.`, text, list),
			fmt.Sprintf("%s में कौन सा? %s।", text, list))
	}
}

func tNeedQuantity(p store.Product) func(form) string {
	return func(f form) string {
		n := name(p, f)
		return pick(f,
			fmt.Sprintf("How much %s? Please say the quantity too.", n),
			fmt.Sprintf("%s kitna? Quantity bhi boliye.", n),
			fmt.Sprintf("%s कितना? मात्रा भी बोलिए।", n))
	}
}

func tUnitMismatch(p store.Product) func(form) string {
	return func(f form) string {
		n, u := name(p, f), unitWord(p.Unit, false, f)
		return pick(f,
			fmt.Sprintf("%s is counted in %s. Please say it again in %s.", n, u, u),
			fmt.Sprintf("%s %s mein hota hai. %s mein phir se boliye.", n, u, u),
			fmt.Sprintf("%s %s में होता है। %s में फिर से बोलिए।", n, u, u))
	}
}

func tWholeOnly(p store.Product) func(form) string {
	return func(f form) string {
		n, u := name(p, f), unitWord(p.Unit, true, f)
		return pick(f,
			fmt.Sprintf("%s only comes in whole %s.", n, u),
			fmt.Sprintf("%s poore %s mein hi hota hai.", n, u),
			fmt.Sprintf("%s पूरे %s में ही होता है।", n, u))
	}
}

func tNotEnoughToSell(p store.Product) func(form) string {
	return func(f form) string {
		n, a := name(p, f), amount(p.Stock, p.Unit, f)
		return pick(f,
			fmt.Sprintf("Only %s of %s in stock, so that can't be sold. Fix the stock in Inventory first.", a, n),
			fmt.Sprintf("%s sirf %s hai, itna nahi bik sakta. Pehle Inventory mein stock theek kijiye.", n, a),
			fmt.Sprintf("%s सिर्फ %s है, इतना नहीं बिक सकता। पहले इन्वेंटरी में स्टॉक ठीक कीजिए।", n, a))
	}
}

func tExpired() func(form) string {
	return func(f form) string {
		return pick(f,
			"That request has expired. Nothing was changed. Please say it again.",
			"Ye purana ho gaya, kuch nahi badla. Phir se boliye.",
			"ये पुराना हो गया, कुछ नहीं बदला। फिर से बोलिए।")
	}
}

func tKeyMissing() func(form) string {
	return func(f form) string {
		return pick(f,
			"LLM key not set. Add LLM_API_KEY to .env and restart.",
			"LLM key set nahi hai. .env mein LLM_API_KEY daal kar restart kijiye.",
			"एलएलएम की सेट नहीं है।")
	}
}

func tBadKey() func(form) string {
	return func(f form) string {
		return pick(f,
			"The LLM key was rejected. Check LLM_API_KEY in .env.",
			"LLM key galat hai. .env mein LLM_API_KEY check kijiye.",
			"एलएलएम की गलत है।")
	}
}

func tBusy() func(form) string {
	return func(f form) string {
		return pick(f,
			"The assistant is busy right now. Please try again in a moment.",
			"Abhi jawab nahi mil raha. Thodi der baad phir boliye.",
			"अभी जवाब नहीं मिल रहा। थोड़ी देर बाद फिर बोलिए।")
	}
}
