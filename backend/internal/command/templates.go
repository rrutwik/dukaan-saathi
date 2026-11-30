package command

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"hackos/internal/insight"
	"hackos/internal/ledger"
	"hackos/internal/model"
	"hackos/internal/store"
)

// Every reply sentence lives here, in three forms: English, Hindi in Roman
// script (screen) and Hindi in Devanagari (speech). Each template returns
// a function of the form, so writer.reply can call it for screen and speech.

type text = func(form) string

func each(parts []text, sep string) text {
	return func(f form) string {
		out := make([]string, len(parts))
		for i, p := range parts {
			out[i] = p(f)
		}
		return strings.Join(out, sep)
	}
}

// ---- Stock and price questions ----

func tStock(p store.Product, today model.Date) text {
	return func(f form) string {
		n := name(p, f)
		sellable := p.Sellable(today)
		expired := p.Stock() - sellable
		var s string
		if sellable == 0 {
			s = pick(f, n+" is out of stock.", n+" khatam hai.", n+" खत्म है।")
		} else {
			a := amount(sellable, p.Unit, f)
			s = pick(f, fmt.Sprintf("%s: %s in stock.", n, a), fmt.Sprintf("%s %s hai.", n, a), fmt.Sprintf("%s %s है।", n, a))
		}
		return s + expiredNote(expired, p.Unit, f)
	}
}

func tEnough(p store.Product, want int64, today model.Date) text {
	return func(f form) string {
		sellable := p.Sellable(today)
		if sellable == 0 {
			return tStock(p, today)(f)
		}
		// The asked amount is said back first, so "dedh kilo" is clearly
		// understood as 1.5 kg and not confused with the total in stock.
		n, a, w := name(p, f), amount(sellable, p.Unit, f), amount(want, p.Unit, f)
		var s string
		if sellable >= want {
			s = pick(f,
				fmt.Sprintf("Yes, %s of %s is there. %s in stock in all.", w, n, a),
				fmt.Sprintf("Haan, %s %s hai. Kul stock %s.", w, n, a),
				fmt.Sprintf("हाँ, %s %s है। कुल स्टॉक %s।", w, n, a))
		} else {
			s = pick(f,
				fmt.Sprintf("No, %s of %s isn't there. Only %s left.", w, n, a),
				fmt.Sprintf("Nahi, %s %s nahi hai. Sirf %s bacha hai.", w, n, a),
				fmt.Sprintf("नहीं, %s %s नहीं है। सिर्फ %s बचा है।", w, n, a))
		}
		return s + expiredNote(p.Stock()-sellable, p.Unit, f)
	}
}

func expiredNote(expired int64, u model.Unit, f form) string {
	if expired <= 0 {
		return ""
	}
	a := amount(expired, u, f)
	return pick(f, fmt.Sprintf(" %s more are expired; don't sell them.", a),
		fmt.Sprintf(" %s aur expire ho chuke hain, unhe mat bechiye.", a),
		fmt.Sprintf(" %s और एक्सपायर हो चुके हैं, उन्हें मत बेचिए।", a))
}

func tPrice(p store.Product) text {
	return func(f form) string {
		n, pr, u, label := name(p, f), price(p.MRPPaise, f), unitWord(p.Unit, false, f), priceLabel(p.Unit, f)
		s := pick(f,
			fmt.Sprintf("%s: %s %s per %s.", n, label, pr, u),
			fmt.Sprintf("%s ka %s %s per %s hai.", n, label, pr, u),
			fmt.Sprintf("%s का %s %s प्रति %s है।", n, label, pr, u))
		if p.Unit.Loose() {
			return s
		}
		var others []string
		for _, b := range p.Batches {
			if b.MRPPaise != p.MRPPaise && !slices.Contains(others, price(b.MRPPaise, f)) {
				others = append(others, price(b.MRPPaise, f))
			}
		}
		if len(others) > 0 {
			o := strings.Join(others, ", ")
			s += pick(f, " Older stock is at "+o+".", " Purana stock "+o+" ka hai.", " पुराना स्टॉक "+o+" का है।")
		}
		return s
	}
}

// lowItem is one product at or below its low-stock level.
type lowItem struct {
	product  store.Product
	sellable int64
	daysLeft float64 // -1 when not selling
}

func tLowStock(items []lowItem) text {
	return func(f form) string {
		if len(items) == 0 {
			return pick(f, "Nothing is running low.", "Sab theek hai, kuch bhi kam nahi hai.", "सब ठीक है, कुछ भी कम नहीं है।")
		}
		parts := make([]string, len(items))
		for i, it := range items {
			s := name(it.product, f) + " " + amount(it.sellable, it.product.Unit, f)
			if it.daysLeft >= 0 {
				s += pick(f, ", ", ", ", ", ") + daysLeft(it.daysLeft, f) + pick(f, " left", " ka", " का")
			}
			parts[i] = s
		}
		list := strings.Join(parts, "; ")
		return pick(f, "Running low: "+list+".", "Ye khatam hone wale hain: "+list+".", "ये खत्म होने वाले हैं: "+list+"।")
	}
}

// ---- Suggestions ----

func tReorders(list []insight.Reorder) text {
	if len(list) == 0 {
		return func(f form) string {
			return pick(f, "Nothing needs ordering right now.", "Abhi kuch mangwane ki zaroorat nahi hai.", "अभी कुछ मँगवाने की ज़रूरत नहीं है।")
		}
	}
	parts := make([]text, len(list))
	for i, r := range list {
		parts[i] = tReorder(r)
	}
	return each(parts, " ")
}

func tReorder(r insight.Reorder) text {
	return func(f form) string {
		n, q, left := name(r.Product, f), amount(r.Qty, r.Product.Unit, f), amount(r.Sellable, r.Product.Unit, f)
		from := ""
		if r.Supplier != nil {
			from = pick(f, " from "+r.Supplier.Name, " "+r.Supplier.Name+" se", " "+r.Supplier.Name+" से")
		}
		var why string
		if r.PerDay > 0 {
			why = pick(f,
				fmt.Sprintf("sells %s, %s left, lasts %s", rate(r.PerDay, r.Product.Unit, f), left, daysLeft(r.DaysLeft, f)),
				fmt.Sprintf("%s bikta hai, %s bacha hai, %s chalega", rate(r.PerDay, r.Product.Unit, f), left, daysLeft(r.DaysLeft, f)),
				fmt.Sprintf("%s बिकता है, %s बचा है, %s चलेगा", rate(r.PerDay, r.Product.Unit, f), left, daysLeft(r.DaysLeft, f)))
		} else {
			why = pick(f, left+" left, below its low-stock level", "sirf "+left+" bacha hai", "सिर्फ "+left+" बचा है")
		}
		return pick(f,
			fmt.Sprintf("Order %s of %s%s (%s).", q, n, from, why),
			fmt.Sprintf("%s %s%s mangwaiye (%s).", q, n, from, why),
			fmt.Sprintf("%s %s%s मँगवाइए (%s)।", q, n, from, why))
	}
}

func tRisks(list []insight.ExpiryRisk) text {
	if len(list) == 0 {
		return func(f form) string {
			return pick(f, "Nothing is close to expiry.", "Kuch bhi expire hone ke kareeb nahi hai.", "कुछ भी एक्सपायर होने के करीब नहीं है।")
		}
	}
	parts := make([]text, len(list))
	for i, r := range list {
		parts[i] = tRisk(r)
	}
	return each(parts, " ")
}

func tRisk(r insight.ExpiryRisk) text {
	return func(f form) string {
		n, u := name(r.Product, f), r.Product.Unit
		all, risk := amount(r.Batch.Qty, u, f), amount(r.AtRisk, u, f)
		when := dateText(r.Batch.ExpiresOn, f)
		sup := pick(f, "the supplier", "supplier", "सप्लायर")
		if r.Supplier != nil {
			sup = r.Supplier.Name
		}
		if r.Action == insight.ActRemove {
			return pick(f,
				fmt.Sprintf("%s: %s expired on %s. Take them off the shelf and claim them from %s with the batch details.", n, all, when, sup),
				fmt.Sprintf("%s: %s %s ko expire ho gaye. Shelf se hataiye aur batch details ke saath %s se claim kijiye.", n, all, when, sup),
				fmt.Sprintf("%s: %s %s को एक्सपायर हो गए। शेल्फ़ से हटाइए और बैच डिटेल्स के साथ %s से क्लेम कीजिए।", n, all, when, sup))
		}
		head := pick(f,
			fmt.Sprintf("%s: %s of %s may not sell before %s.", n, risk, all, when),
			fmt.Sprintf("%s: %s mein se %s %s tak shayad na bike.", n, all, risk, when),
			fmt.Sprintf("%s: %s में से %s %s तक शायद न बिके।", n, all, risk, when))
		var act string
		switch r.Action {
		case insight.ActDiscount:
			act = pick(f, " Offer a discount or a combo to clear it.", " Discount ya combo dekar nikaliye.", " डिस्काउंट या कॉम्बो देकर निकालिए।")
		case insight.ActReturn:
			act = pick(f, " Return them to "+sup+" while returns are still accepted.",
				" "+sup+" ko return kar dijiye, abhi return ho sakta hai.",
				" "+sup+" को रिटर्न कर दीजिए, अभी रिटर्न हो सकता है।")
		default:
			act = pick(f, " Sell this batch first.", " Ye batch pehle bechiye.", " ये बैच पहले बेचिए।")
		}
		return head + act
	}
}

func tDead(d insight.Dead) text {
	return func(f form) string {
		n, money, stock := name(d.Product, f), price(d.Paise, f), amount(d.Product.Stock(), d.Product.Unit, f)
		return pick(f,
			fmt.Sprintf("%s: no sales in %d days; %s is stuck in %s. Try a discount or stop reordering.", n, d.Days, money, stock),
			fmt.Sprintf("%s: %d din se nahi bika; %s ka maal (%s) pada hai. Discount dijiye ya dobara mat mangwaiye.", n, d.Days, money, stock),
			fmt.Sprintf("%s: %d दिन से नहीं बिका; %s का माल पड़ा है। डिस्काउंट दीजिए या दोबारा मत मँगवाइए।", n, d.Days, money))
	}
}

// tToday summarises the day. Profit and losses are only for the owner.
func tToday(d insight.Day, business bool) text {
	return func(f form) string {
		if d.Sales == 0 && d.Received == 0 && d.Discarded == 0 {
			return pick(f, "Nothing recorded today yet.", "Aaj abhi tak kuch record nahi hua.", "आज अभी तक कुछ रिकॉर्ड नहीं हुआ।")
		}
		in := price(d.RevenuePaise, f)
		var s string
		switch {
		case business && d.ProfitPaise < 0:
			loss := price(-d.ProfitPaise, f)
			s = pick(f,
				fmt.Sprintf("Today: %d sales, %s in, but a %s loss on what was sold.", d.Sales, in, loss),
				fmt.Sprintf("Aaj: %d bikri, %s aaye, lekin bechi cheezon par %s ka nuksan.", d.Sales, in, loss),
				fmt.Sprintf("आज: %d बिक्री, %s आए, लेकिन बेची चीज़ों पर %s का नुकसान।", d.Sales, in, loss))
		case business:
			profit := price(d.ProfitPaise, f)
			s = pick(f,
				fmt.Sprintf("Today: %d sales, %s in, %s profit.", d.Sales, in, profit),
				fmt.Sprintf("Aaj: %d bikri, %s aaye, %s munafa.", d.Sales, in, profit),
				fmt.Sprintf("आज: %d बिक्री, %s आए, %s मुनाफ़ा।", d.Sales, in, profit))
		default:
			s = pick(f,
				fmt.Sprintf("Today: %d sales, %s in.", d.Sales, in),
				fmt.Sprintf("Aaj: %d bikri, %s aaye.", d.Sales, in),
				fmt.Sprintf("आज: %d बिक्री, %s आए।", d.Sales, in))
		}
		if d.Received > 0 {
			s += pick(f, fmt.Sprintf(" %d deliveries.", d.Received), fmt.Sprintf(" %d baar maal aaya.", d.Received), fmt.Sprintf(" %d बार माल आया।", d.Received))
		}
		if d.Discarded > 0 && business {
			loss := price(d.LossPaise, f)
			s += pick(f, " Loss from thrown-away stock: "+loss+".", " Phenke gaye maal ka nuksan: "+loss+".", " फेंके गए माल का नुकसान: "+loss+"।")
		}
		if len(d.BelowCost) > 0 && business {
			list := strings.Join(d.BelowCost, ", ")
			s += pick(f,
				" Sold below cost: "+list+". If a delivery's total price was saved as the cost per unit, fix the cost in Inventory.",
				" Cost se kam mein bika: "+list+". Agar maal ka poora daam per unit cost ban gaya, to Inventory mein cost theek kijiye.",
				" लागत से कम में बिका: "+list+"। इन्वेंटरी में लागत चेक कीजिए।")
		}
		return s
	}
}

func tSellFirst(sf insight.SellFirst, today model.Date) text {
	return func(f form) string {
		p := sf.Product
		n := name(p, f)
		var s string
		switch len(sf.Order) {
		case 0:
			s = pick(f, "There is no "+n+" to sell.", n+" bechne ke liye nahi hai.", n+" बेचने के लिए नहीं है।")
		case 1:
			s = pick(f,
				fmt.Sprintf("%s has one batch: %s.", n, batchText(sf.Order[0], p.Unit, f)),
				fmt.Sprintf("%s ka ek hi batch hai: %s.", n, batchText(sf.Order[0], p.Unit, f)),
				fmt.Sprintf("%s का एक ही बैच है: %s।", n, batchText(sf.Order[0], p.Unit, f)))
		default:
			first, next := sf.Order[0], sf.Order[1]
			var why string
			switch {
			case first.ExpiresOn != "" && first.ExpiresOn != next.ExpiresOn:
				why = pick(f, "it expires first, on "+dateText(first.ExpiresOn, f),
					"ye pehle expire hoga, "+dateText(first.ExpiresOn, f)+" ko",
					"ये पहले एक्सपायर होगा, "+dateText(first.ExpiresOn, f)+" को")
			case first.MRPPaise < next.MRPPaise:
				why = pick(f, "it's older stock at the old MRP", "ye purana stock hai, purane MRP wala", "ये पुराना स्टॉक है, पुराने एमआरपी वाला")
			default:
				why = pick(f, "it came in earlier", "ye pehle aaya tha", "ये पहले आया था")
			}
			s = pick(f,
				fmt.Sprintf("Sell %s first (%s), because %s.", n, batchText(first, p.Unit, f), why),
				fmt.Sprintf("Pehle %s bechiye (%s), kyunki %s.", n, batchText(first, p.Unit, f), why),
				fmt.Sprintf("पहले %s बेचिए (%s), क्योंकि %s।", n, batchText(first, p.Unit, f), why))
		}
		var expired int64
		for _, b := range sf.Expired {
			expired += b.Qty
		}
		return s + expiredNote(expired, p.Unit, f)
	}
}

// batchText describes a batch: "4 packets, MRP ₹14, expires 24 Dec".
// Loose goods show no price: they all sell at the current rate.
func batchText(b ledger.Batch, u model.Unit, f form) string {
	s := amount(b.Qty, u, f)
	if !u.Loose() {
		s += ", " + priceLabel(u, f) + " " + price(b.MRPPaise, f)
	}
	if b.ExpiresOn != "" {
		s += pick(f, ", expires "+dateText(b.ExpiresOn, f), ", expiry "+dateText(b.ExpiresOn, f), ", एक्सपायरी "+dateText(b.ExpiresOn, f))
	}
	return s
}

// ---- Stock changes ----

// change pairs a ledger step with its product, for confirm and done text.
type change struct {
	step    ledger.Step
	product store.Product
	result  ledger.StepResult
	effects []ledger.Effect
}

// productChanges is every change to one product in one command, in spoken order.
type productChanges struct {
	product store.Product
	changes []change
}

// before is the stock before the first change, after the stock after the last.
func (g productChanges) before() int64 { return g.changes[0].result.Before }
func (g productChanges) after() int64  { return g.changes[len(g.changes)-1].result.After }

// groupByProduct keeps the order in which products were first mentioned.
func groupByProduct(changes []change) []productChanges {
	var out []productChanges
	index := map[int64]int{}
	for _, c := range changes {
		i, ok := index[c.product.ID]
		if !ok {
			i = len(out)
			index[c.product.ID] = i
			out = append(out, productChanges{product: c.product})
		}
		out[i].changes = append(out[i].changes, c)
	}
	return out
}

// tConfirm is one short sentence per product:
// "Maggi: 140 packet aaye (27 Nov), 100 packet bike. Stock 4 se 44 packet. Sahi hai?"
// Prices and batches are on the card lines, not in the sentence. When the
// command wasn't clearly understood, heard is set and the card asks
// "Kya aapne '…' kaha?" first instead.
func tConfirm(groups []productChanges, today model.Date, heard string) text {
	return func(f form) string {
		lines := make([]string, len(groups))
		for i, g := range groups {
			lines[i] = groupLine(g, today, f)
		}
		changes := strings.Join(lines, " ")
		if heard != "" {
			return pick(f,
				fmt.Sprintf("I'm not sure I heard right. Did you say “%s”? %s", heard, changes),
				fmt.Sprintf("Pakka samajh nahi aaya. Kya aapne “%s” kaha? %s", heard, changes),
				fmt.Sprintf("पक्का समझ नहीं आया। क्या आपने %s कहा? %s", heard, changes))
		}
		return changes + pick(f, " Is that right?", " Sahi hai?", " सही है?")
	}
}

// tChecks is spoken with a confirm card that has look-alike numbers:
// "Please check the number: fifteen, not fifty." The card shows them large.
func tChecks(checks []Check) text {
	return func(f form) string {
		parts := make([]string, len(checks))
		for i, c := range checks {
			said, _ := strconv.Atoi(c.Said)
			not, _ := strconv.Atoi(c.Not)
			parts[i] = pick(f,
				numberWord(said, f)+", not "+numberWord(not, f),
				numberWord(said, f)+", "+numberWord(not, f)+" nahi",
				numberWord(said, f)+", "+numberWord(not, f)+" नहीं")
		}
		list := strings.Join(parts, "; ")
		return pick(f, "Please check the number: "+list+".", "Number dhyan se dekhiye: "+list+".", "नंबर ध्यान से देखिए: "+list+"।")
	}
}

// ---- Undo ----

func tUndone(products []doneProduct) text {
	return func(f form) string {
		return pick(f, "Undone. ", "Undo ho gaya. ", "अनडू हो गया। ") + stockLeft(products, f)
	}
}

func tAlreadyUndone() text {
	return func(f form) string {
		return pick(f, "This was already undone.", "Ye pehle hi undo ho chuka hai.", "ये पहले ही अनडू हो चुका है।")
	}
}

func tUndoTooLate() text {
	return func(f form) string {
		return pick(f,
			"Undo is only possible for 10 minutes. Fix the count in Inventory instead.",
			"Undo sirf 10 minute tak hota hai. Inventory mein count theek kijiye.",
			"अनडू सिर्फ दस मिनट तक होता है। इन्वेंटरी में काउंट ठीक कीजिए।")
	}
}

func tUndoOwnerOnly() text {
	return func(f form) string {
		return pick(f,
			"Only the owner can undo a delivery. Nothing was changed.",
			"Naye maal ka undo sirf Owner kar sakte hain. Kuch nahi badla.",
			"नए माल का अनडू सिर्फ ओनर कर सकते हैं। कुछ नहीं बदला।")
	}
}

func tUndoUsed(p store.Product) text {
	return func(f form) string {
		n := name(p, f)
		return pick(f,
			fmt.Sprintf("Can't undo: some of this %s has been sold or removed since. Nothing was changed. Fix the count in Inventory.", n),
			fmt.Sprintf("Undo nahi ho sakta: is %s mein se kuch bik ya hat chuka hai. Kuch nahi badla. Inventory mein count theek kijiye.", n),
			fmt.Sprintf("अनडू नहीं हो सकता, इस %s में से कुछ बिक या हट चुका है। कुछ नहीं बदला।", n))
	}
}

func groupLine(g productChanges, today model.Date, f form) string {
	u := g.product.Unit
	phrases := make([]string, len(g.changes))
	var mrpNote string
	for i, c := range g.changes {
		phrases[i] = stepPhrase(c, today, f)
		if c.result.NewMRP != 0 {
			label, nw, old := priceLabel(u, f), price(c.result.NewMRP, f), price(c.result.OldMRP, f)
			mrpNote = pick(f,
				fmt.Sprintf(" New %s %s (was %s).", label, nw, old),
				fmt.Sprintf(" Naya %s %s (pehle %s).", label, nw, old),
				fmt.Sprintf(" नया %s %s, पहले %s।", label, nw, old))
		}
	}
	before, after := number(g.before(), u), amount(g.after(), u, f)
	stock := pick(f,
		fmt.Sprintf("Stock %s → %s.", before, after),
		fmt.Sprintf("Stock %s se %s.", before, after),
		fmt.Sprintf("स्टॉक %s से %s।", before, after))
	end := pick(f, ". ", ". ", "। ")
	return name(g.product, f) + ": " + strings.Join(phrases, ", ") + end + stock + mrpNote
}

// stepPhrase is one change in a few words: "100 packet bike", "sold 5 packets at ₹9 per packet".
func stepPhrase(c change, today model.Date, f form) string {
	u := c.product.Unit
	q := amount(c.step.Qty, u, f)
	var s string
	switch c.step.Kind {
	case model.MoveReceived:
		s = pick(f, "received "+q, q+" aaye", q+" आए")
	case model.MoveSale:
		s = pick(f, "sold "+q, q+" bike", q+" बिके")
		if c.step.SalePaise != 0 {
			pr, per := price(c.step.SalePaise, f), unitWord(u, false, f)
			s += pick(f, " at "+pr+" per "+per, " "+pr+" per "+per+" mein", " "+pr+" प्रति "+per+" में")
		}
	default:
		s = pick(f, "removed "+q, q+" hataye", q+" हटाए")
	}
	if c.step.On != today {
		d := dateText(c.step.On, f)
		s += pick(f, " ("+d+")", " ("+d+")", " "+d+" को")
	}
	return s
}

// receivedDetails describes a delivery: "MRP ₹15, cost ₹12, expiry 24 Dec".
func receivedDetails(e ledger.Effect, u model.Unit, f form) string {
	s := priceLabel(u, f) + " " + price(e.MRPPaise, f) + pick(f, ", cost ", ", cost ", ", लागत ") + price(e.CostPaise, f)
	if e.ExpiresOn != "" {
		s += pick(f, ", expiry ", ", expiry ", ", एक्सपायरी ") + dateText(e.ExpiresOn, f)
	}
	return s
}

// changeLines are the small lines under a product in the confirm card, one
// per change: "+140 · MRP ₹15, cost ₹12 · 27 Nov", "−100 · 4 @ ₹14, 96 @ ₹15".
// Every number said is shown in digits here, so it can be checked.
func changeLines(g productChanges, today model.Date, f form) []string {
	u := g.product.Unit
	out := make([]string, len(g.changes))
	for i, c := range g.changes {
		q := number(c.step.Qty, u)
		var s string
		switch c.step.Kind {
		case model.MoveReceived:
			s = "+" + q + " · " + receivedDetails(c.effects[0], u, f)
		case model.MoveSale:
			parts := make([]string, len(c.effects))
			for j, e := range c.effects {
				parts[j] = number(-e.Delta, u) + " @ " + price(e.PricePaise, f)
			}
			if len(parts) == 1 {
				s = "−" + q + " @ " + price(c.effects[0].PricePaise, f)
			} else {
				s = "−" + q + " · " + strings.Join(parts, ", ")
			}
		default:
			s = "−" + q + " · " + pick(f, "removed", "hataye", "हटाए")
		}
		if c.step.On != today {
			s += " · " + dateText(c.step.On, f)
		}
		out[i] = s
	}
	return out
}

// doneProduct is one product's stock after a confirmed change.
type doneProduct struct {
	product  store.Product
	sellable int64
}

func tDone(products []doneProduct) text {
	return func(f form) string {
		return pick(f, "Done. ", "Ho gaya. ", "हो गया। ") + stockLeft(products, f)
	}
}

// tAlreadyDone answers a repeated Yes: the change was saved the first time.
func tAlreadyDone(products []doneProduct) text {
	return func(f form) string {
		return pick(f, "This was already saved; no need to say it again. ",
			"Ye pehle hi save ho chuka hai, dobara bolne ki zaroorat nahi. ",
			"ये पहले ही सेव हो चुका है, दोबारा बोलने की ज़रूरत नहीं। ") + stockLeft(products, f)
	}
}

// stockLeft is "Maggi ab 44 packet hai." for each product.
func stockLeft(products []doneProduct, f form) string {
	lines := make([]string, len(products))
	for i, d := range products {
		n, left := name(d.product, f), amount(d.sellable, d.product.Unit, f)
		lines[i] = pick(f,
			fmt.Sprintf("%s: %s left.", n, left),
			fmt.Sprintf("%s ab %s hai.", n, left),
			fmt.Sprintf("%s अब %s है।", n, left))
	}
	return strings.Join(lines, " ")
}

func tAboveMRP(p store.Product, pricePaise, mrp int64) text {
	return func(f form) string {
		n, pr, m := name(p, f), price(pricePaise, f), price(mrp, f)
		return pick(f,
			fmt.Sprintf("Can't sell %s at %s: its MRP is %s, and selling above MRP isn't allowed. Nothing was changed.", n, pr, m),
			fmt.Sprintf("%s %s mein nahi bik sakta: MRP %s hai, MRP se zyada lena allowed nahi. Kuch nahi badla.", n, pr, m),
			fmt.Sprintf("%s %s में नहीं बिक सकता, एमआरपी %s है, एमआरपी से ज़्यादा लेना अलाउड नहीं। कुछ नहीं बदला।", n, pr, m))
	}
}

func tNotEnough(p store.Product, e *ledger.NotEnoughError, kind model.MovementKind) text {
	return func(f form) string {
		n, want, usable := name(p, f), amount(e.Wanted, p.Unit, f), amount(e.Usable, p.Unit, f)
		var s string
		if kind == model.MoveSale {
			s = pick(f,
				fmt.Sprintf("Only %s of %s can be sold, so %s can't be recorded.", usable, n, want),
				fmt.Sprintf("%s sirf %s bech sakte hain, %s record nahi ho sakta.", n, usable, want),
				fmt.Sprintf("%s सिर्फ %s बेच सकते हैं, %s रिकॉर्ड नहीं हो सकता।", n, usable, want))
			if e.Expired > 0 {
				ex := amount(e.Expired, p.Unit, f)
				s += pick(f, " ("+ex+" more are expired.)", " ("+ex+" expire ho chuke hain.)", " "+ex+" एक्सपायर हो चुके हैं।")
			}
		} else {
			s = pick(f,
				fmt.Sprintf("There is only %s of %s, so %s can't be removed.", usable, n, want),
				fmt.Sprintf("%s sirf %s hai, %s nahi hata sakte.", n, usable, want),
				fmt.Sprintf("%s सिर्फ %s है, %s नहीं हटा सकते।", n, usable, want))
		}
		return s + pick(f, " Nothing was changed. Check the stock in Inventory.", " Kuch nahi badla. Inventory mein stock check kijiye.", " कुछ नहीं बदला।")
	}
}

func tOwnerOnlyDelivery() text {
	return func(f form) string {
		return pick(f,
			"Only the owner can record deliveries. Nothing was changed. Please ask the owner, or switch to Owner.",
			"Naya maal sirf Owner record kar sakte hain. Kuch nahi badla. Owner se kahiye.",
			"नया माल सिर्फ ओनर रिकॉर्ड कर सकते हैं। कुछ नहीं बदला। ओनर से कहिए।")
	}
}

func tOwnerOnlyPrice(p store.Product) text {
	return func(f form) string {
		n, label := name(p, f), priceLabel(p.Unit, f)
		return pick(f,
			fmt.Sprintf("Only the owner can sell %s at a different price. Say it again without the price to record it at the %s, or ask the owner.", n, label),
			fmt.Sprintf("%s alag daam pe sirf Owner bech sakte hain. Bina daam ke phir boliye, %s pe record hoga, ya Owner se kahiye.", n, label),
			fmt.Sprintf("%s अलग दाम पे सिर्फ ओनर बेच सकते हैं। बिना दाम के फिर बोलिए, %s पे रिकॉर्ड होगा, या ओनर से कहिए।", n, label))
	}
}

func tCostAboveMRP(p store.Product, cost, mrp int64) text {
	return func(f form) string {
		n, c, m, u, label := name(p, f), price(cost, f), price(mrp, f), unitWord(p.Unit, false, f), priceLabel(p.Unit, f)
		return pick(f,
			fmt.Sprintf("The cost %s is more than the %s %s per %s. Was %s the total? Say the cost per %s, e.g. “140 %s came at 12 rupees each”. Nothing was changed.", c, label, m, u, c, u, n),
			fmt.Sprintf("Cost %s, %s %s per %s se zyada hai. Kya %s poora daam tha? Ek %s ka daam boliye, jaise “140 %s aaye 12 rupee wale”. Kuch nahi badla.", c, label, m, u, c, u, n),
			fmt.Sprintf("लागत %s, %s %s प्रति %s से ज़्यादा है। क्या %s पूरा दाम था? एक %s का दाम बोलिए। कुछ नहीं बदला।", c, label, m, u, c, u))
	}
}

func tExpiryPast(p store.Product, d model.Date) text {
	return func(f form) string {
		n, when := name(p, f), dateText(d, f)
		return pick(f,
			fmt.Sprintf("The expiry for %s (%s) has already passed. Please check the date and say it again.", n, when),
			fmt.Sprintf("%s ki expiry (%s) nikal chuki hai. Date check karke phir boliye.", n, when),
			fmt.Sprintf("%s की एक्सपायरी (%s) निकल चुकी है। तारीख चेक करके फिर बोलिए।", n, when))
	}
}

// ---- Notes: things said that couldn't be used ----

func nBadDate() text {
	return func(f form) string {
		return pick(f, "The date wasn't clear (or was more than 30 days ago), so it's logged as today.",
			"Date samajh nahi aayi (ya 30 din se purani hai), isliye aaj ki entry hai.", "")
	}
}

func nBadExpiry() text {
	return func(f form) string {
		return pick(f, "The expiry date wasn't clear, so the delivery is saved without one.",
			"Expiry date samajh nahi aayi, isliye bina expiry ke save hoga.", "")
	}
}

func nIgnoredPrice() text {
	return func(f form) string {
		return pick(f, "Cost and MRP are only saved for deliveries; the price said with this sale or removal was ignored.",
			"Cost aur MRP sirf naye maal ke liye save hote hain; is entry ka price nahi liya.", "")
	}
}

func nUnknownPart() text {
	return func(f form) string {
		return pick(f, "Part of that wasn't understood and was skipped.", "Ek hissa samajh nahi aaya, use chhod diya.", "")
	}
}

// ---- Clarify and errors ----

// tAck answers "theek hai" or "maine order kar diya". An order placed isn't
// stock yet, so the owner is told how to record it when it arrives.
func tAck(role model.Role) text {
	return func(f form) string {
		if !role.MayRecord(model.MoveReceived) {
			return pick(f, "OK.", "Theek hai.", "ठीक है।")
		}
		return pick(f,
			`OK. When ordered stock arrives, tell me, e.g. "83 packets of Maggi came".`,
			`Theek hai. Jab maal aaye tab bataiye, jaise "Maggi 83 packet aaye".`,
			"ठीक है। जब माल आए तब बताइए, जैसे मैगी तिरासी पैकेट आए।")
	}
}

func tCancelled() text {
	return func(f form) string {
		return pick(f, "OK, nothing was changed.", "Theek hai, kuch nahi badla.", "ठीक है, कुछ नहीं बदला।")
	}
}

func tNotUnderstood() text {
	return func(f form) string {
		return pick(f,
			`Sorry, I didn't understand. Try something like "Sold 5 packets of Parle-G".`,
			`Maaf kijiye, samajh nahi aaya. Aise boliye: "Paanch packet Parle-G bik gaye".`,
			"माफ़ कीजिए, समझ नहीं आया। फिर से बोलिए।")
	}
}

func tNotFound(s string) text {
	return func(f form) string {
		return pick(f,
			fmt.Sprintf(`Couldn't find "%s" in the shop's list.`, s),
			fmt.Sprintf(`"%s" dukaan ki list mein nahi mila.`, s),
			fmt.Sprintf("%s दुकान की लिस्ट में नहीं मिला।", s))
	}
}

func tAmbiguous(s string, options []store.Product) text {
	return func(f form) string {
		names := make([]string, len(options))
		for i, p := range options {
			names[i] = name(p, f)
		}
		list := orList(names, f)
		return pick(f,
			fmt.Sprintf(`Which "%s"? %s.`, s, list),
			fmt.Sprintf(`"%s" mein kaunsa? %s.`, s, list),
			fmt.Sprintf("%s में कौन सा? %s।", s, list))
	}
}

func tNeedQuantity(p store.Product) text {
	return func(f form) string {
		n := name(p, f)
		return pick(f,
			fmt.Sprintf("How much %s? Please say the quantity too.", n),
			fmt.Sprintf("%s kitna? Quantity bhi boliye.", n),
			fmt.Sprintf("%s कितना? मात्रा भी बोलिए।", n))
	}
}

func tUnitMismatch(p store.Product) text {
	return func(f form) string {
		n, u := name(p, f), unitWord(p.Unit, false, f)
		return pick(f,
			fmt.Sprintf("%s is counted in %s. Please say it again in %s.", n, u, u),
			fmt.Sprintf("%s %s mein hota hai. %s mein phir se boliye.", n, u, u),
			fmt.Sprintf("%s %s में होता है। %s में फिर से बोलिए।", n, u, u))
	}
}

func tWholeOnly(p store.Product) text {
	return func(f form) string {
		n, u := name(p, f), unitWord(p.Unit, true, f)
		return pick(f,
			fmt.Sprintf("%s only comes in whole %s.", n, u),
			fmt.Sprintf("%s poore %s mein hi hota hai.", n, u),
			fmt.Sprintf("%s पूरे %s में ही होता है।", n, u))
	}
}

func tExpired() text {
	return func(f form) string {
		return pick(f,
			"That request has expired. Nothing was changed. Please say it again.",
			"Ye purana ho gaya, kuch nahi badla. Phir se boliye.",
			"ये पुराना हो गया, कुछ नहीं बदला। फिर से बोलिए।")
	}
}

func tKeyMissing() text {
	return func(f form) string {
		return pick(f,
			"LLM key not set. Add LLM_API_KEY to .env and restart.",
			"LLM key set nahi hai. .env mein LLM_API_KEY daal kar restart kijiye.",
			"एलएलएम की सेट नहीं है।")
	}
}

func tBadKey() text {
	return func(f form) string {
		return pick(f,
			"The LLM key was rejected. Check LLM_API_KEY in .env.",
			"LLM key galat hai. .env mein LLM_API_KEY check kijiye.",
			"एलएलएम की गलत है।")
	}
}

func tVoiceKeyMissing() text {
	return func(f form) string {
		return pick(f,
			"Voice key not set. Add SARVAM_API_KEY (or GROQ_API_KEY) to .env and restart. You can type instead.",
			"Voice key set nahi hai. .env mein SARVAM_API_KEY (ya GROQ_API_KEY) daal kar restart kijiye. Abhi likh kar bhejiye.",
			"वॉइस की सेट नहीं है। अभी लिख कर भेजिए।")
	}
}

func tVoiceBadKey() text {
	return func(f form) string {
		return pick(f,
			"The voice key was rejected. Check SARVAM_API_KEY in .env. You can type instead.",
			"Voice key galat hai. .env mein SARVAM_API_KEY check kijiye. Abhi likh kar bhejiye.",
			"वॉइस की गलत है। अभी लिख कर भेजिए।")
	}
}

func tNothingHeard() text {
	return func(f form) string {
		return pick(f,
			"I didn't hear anything. Hold the mic button while you speak.",
			"Kuch sunai nahi diya. Mic button dabaa kar rakhiye aur boliye.",
			"कुछ सुनाई नहीं दिया। माइक बटन दबा कर रखिए और बोलिए।")
	}
}

func tVoiceLimit() text {
	return func(f form) string {
		return pick(f,
			"Today's voice limit for the demo is used up. Please type the command instead.",
			"Aaj ki voice limit khatam ho gayi. Command likh kar bhejiye.",
			"आज की वॉइस लिमिट खत्म हो गई। कमांड लिख कर भेजिए।")
	}
}

func tDailyLimit() text {
	return func(f form) string {
		return pick(f,
			"Today's limit for the demo is used up. Please try again tomorrow.",
			"Aaj ki limit khatam ho gayi. Kal phir try kijiye.",
			"आज की लिमिट खत्म हो गई। कल फिर ट्राई कीजिए।")
	}
}

func tBusy() text {
	return func(f form) string {
		return pick(f,
			"The assistant is busy right now. Please try again in a moment.",
			"Abhi jawab nahi mil raha. Thodi der baad phir boliye.",
			"अभी जवाब नहीं मिल रहा। थोड़ी देर बाद फिर बोलिए।")
	}
}
