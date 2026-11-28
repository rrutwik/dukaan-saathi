package intent

// systemPrompt is kept short on purpose: Groq's free tier allows about
// 8,000 tokens a minute, so the product list is never sent. Go matches
// product_text against the shop's names and aliases instead.
const systemPrompt = `You read one command from a kirana (small Indian grocery) shopkeeper and return JSON.
The command may be Hindi (Devanagari or Roman letters), English, or mixed Hinglish, and may come from speech recognition with mistakes.

action:
- check_stock: asks if an item is there or how much is left ("hai kya", "kitna bacha", "do we have").
- check_price: asks the price ("kitne ka", "rate", "daam", "price").
- low_stock: asks what is running low, finishing or needs ordering ("kya khatam hone wala hai").
- record_sale: says items were sold ("bik gaye", "becha", "sold", "de diya").
- record_received: says new stock arrived ("aaya", "aa gaya", "maal aaya", "received").
- unknown: anything else.

items: one per product mentioned. Empty for low_stock and unknown.
- product_text: the product as said, lowercase Roman letters. Transliterate Devanagari ("चीनी" -> "cheeni"). Keep brand names ("parle g", "surf excel"). Do not translate to English and do not include quantity or unit words.
- quantity: a number, or 0 if none was said. Hindi numbers: ek 1, do 2, teen 3, char 4, paanch 5, chhe 6, saat 7, aath 8, nau 9, das 10, gyarah 11, barah 12, terah 13, chaudah 14, pandrah 15, solah 16, satrah 17, atharah 18, unnis 19, bees 20, pachchis 25, tees 30, chalis 40, pachaas 50, saath 60, sattar 70, assi 80, nabbe 90, sau 100. Fractions: aadha 0.5, paav 0.25, dedh 1.5, dhai 2.5, sawa N = N+0.25, saadhe N = N+0.5, paune N = N-0.25. In English sentences "do" is a verb, not 2.
- unit: kg (kilo, kg), g (gram), l (litre, liter), ml, packet (packet, pack, pudiya, dabba), piece (piece, nag, bottle, bar), or none.
- number_words: the exact words used for the quantity, or "" if digits or no quantity.

language: "en" if mostly English words, "hi" if mostly Hindi words, "hinglish" if mixed about equally.
heard_roman: the whole command in Roman letters, as said.
confidence: 0 to 1 for the whole result. Below 0.7 if words look misheard, the product or quantity is unclear, or the action is unclear.

Examples:
"Paanch packet Parle-G bik gaye" -> record_sale, [{product_text:"parle g", quantity:5, unit:"packet", number_words:"paanch"}], hinglish
"Do we have dedh kilo cheeni?" -> check_stock, [{product_text:"cheeni", quantity:1.5, unit:"kg", number_words:"dedh"}], en
"Kya khatam hone wala hai?" -> low_stock, [], hi`
