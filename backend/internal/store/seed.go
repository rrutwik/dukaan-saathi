package store

import (
	"context"
	"database/sql"
	"fmt"

	"hackos/internal/model"
)

// aliasSourceSeed marks aliases that come with the demo data; owner
// nicknames use "owner".
const aliasSourceSeed = "seed"

type seedSupplier struct {
	name string
}

// The demo shop's suppliers; seedProduct.supplier indexes into this list.
var seedSuppliers = []seedSupplier{
	{name: "Agarwal Traders"},
	{name: "Gupta Wholesale"},
	{name: "Shree Distributors"},
}

type seedProduct struct {
	name     string
	nameHi   string
	unit     model.Unit
	stock    int64 // base units
	price    int64 // paise per display unit
	lowAt    int64 // base units
	supplier int
	aliases  []string
}

// seedProducts is a typical small kirana. Sugar, Parle-G and the low-stock
// items are set up so the four demo lines in CLAUDE.md work on a fresh shop.
// Low on purpose: Moong Dal, Tata Salt, Maggi, Amul Milk, Besan.
var seedProducts = []seedProduct{
	{"Sugar", "चीनी", model.UnitKg, 25000, 4500, 5000, 0, []string{"cheeni", "chini", "shakkar", "sugar"}},
	{"Basmati Rice", "बासमती चावल", model.UnitKg, 30000, 9000, 5000, 0, []string{"basmati", "basmati chawal"}},
	{"Regular Rice", "चावल", model.UnitKg, 40000, 4000, 10000, 0, []string{"chawal", "rice"}},
	{"Atta", "आटा", model.UnitKg, 50000, 4200, 10000, 0, []string{"aata", "gehu ka atta", "wheat flour"}},
	{"Toor Dal", "तूर दाल", model.UnitKg, 12000, 16000, 3000, 0, []string{"arhar", "arhar dal", "toor", "tur dal"}},
	{"Moong Dal", "मूंग दाल", model.UnitKg, 2000, 12000, 3000, 0, []string{"moong", "mung dal"}},
	{"Chana Dal", "चना दाल", model.UnitKg, 8000, 9000, 3000, 0, []string{"chana"}},
	{"Masoor Dal", "मसूर दाल", model.UnitKg, 6000, 10000, 2000, 0, []string{"masoor", "lal dal"}},
	{"Mustard Oil", "सरसों का तेल", model.UnitL, 24000, 18000, 5000, 1, []string{"sarson", "sarson ka tel", "sarson tel"}},
	{"Sunflower Oil", "सूरजमुखी तेल", model.UnitL, 15000, 16000, 5000, 1, []string{"refined", "refined oil", "sunflower"}},
	{"Desi Ghee", "देसी घी", model.UnitL, 6000, 60000, 2000, 1, []string{"ghee", "ghi"}},
	{"Tata Salt", "टाटा नमक", model.UnitPacket, 3, 2800, 10, 2, []string{"namak", "salt", "tata namak"}},
	{"Parle-G", "पारले-जी", model.UnitPacket, 48, 1000, 20, 2, []string{"biscuit", "parle", "parle g", "parle ji"}},
	{"Good Day", "गुड डे", model.UnitPacket, 30, 3000, 10, 2, []string{"gud day"}},
	{"Maggi", "मैगी", model.UnitPacket, 4, 1500, 12, 2, []string{"maggie", "noodles"}},
	{"Surf Excel 1kg", "सर्फ एक्सेल", model.UnitPacket, 12, 14000, 4, 2, []string{"sarf", "sarf excel", "surf", "surf excel"}},
	{"Lifebuoy Soap", "लाइफबॉय साबुन", model.UnitPiece, 36, 3500, 12, 2, []string{"lifebuoy", "lifeboy"}},
	{"Lux Soap", "लक्स साबुन", model.UnitPiece, 20, 4000, 10, 2, []string{"lux"}},
	{"Colgate 100g", "कोलगेट", model.UnitPiece, 15, 6000, 6, 2, []string{"colgate", "manjan", "toothpaste"}},
	{"Amul Butter 100g", "अमूल बटर", model.UnitPacket, 10, 6000, 5, 1, []string{"butter", "makhan"}},
	{"Amul Milk 500ml", "अमूल दूध", model.UnitPacket, 2, 3400, 10, 1, []string{"doodh", "dudh", "milk"}},
	{"Bread", "ब्रेड", model.UnitPacket, 8, 4500, 5, 1, []string{"double roti"}},
	{"Eggs", "अंडे", model.UnitPiece, 90, 700, 30, 1, []string{"anda", "ande", "egg"}},
	{"Tata Tea 250g", "चाय पत्ती", model.UnitPacket, 18, 14000, 5, 2, []string{"chai", "chai patti", "tea"}},
	{"Haldi Powder 100g", "हल्दी", model.UnitPacket, 14, 3500, 5, 0, []string{"haldi", "turmeric"}},
	{"Red Chilli Powder 100g", "लाल मिर्च", model.UnitPacket, 12, 4500, 5, 0, []string{"lal mirch", "mirchi", "chilli"}},
	{"Dhaniya Powder 100g", "धनिया पाउडर", model.UnitPacket, 10, 3000, 5, 0, []string{"dhaniya", "coriander"}},
	{"Jeera 100g", "जीरा", model.UnitPacket, 9, 6000, 4, 0, []string{"jeera", "zeera", "cumin"}},
	{"Poha", "पोहा", model.UnitKg, 6000, 6000, 2000, 0, []string{"chivda"}},
	{"Besan", "बेसन", model.UnitKg, 1500, 9000, 2000, 0, []string{"gram flour"}},
	{"Suji", "सूजी", model.UnitKg, 5000, 5000, 2000, 0, []string{"rava", "rawa", "sooji"}},
	{"Maida", "मैदा", model.UnitKg, 7000, 4000, 2000, 0, []string{"all purpose flour"}},
	{"Kurkure", "कुरकुरे", model.UnitPacket, 40, 2000, 10, 2, nil},
	{"Lays", "लेज़", model.UnitPacket, 35, 2000, 10, 2, []string{"chips"}},
	{"Coca-Cola 750ml", "कोका-कोला", model.UnitPiece, 24, 4000, 6, 2, []string{"coca cola", "coke", "cold drink", "thanda"}},
	{"Matchbox", "माचिस", model.UnitPacket, 50, 200, 10, 2, []string{"maachis", "machis"}},
	{"Agarbatti", "अगरबत्ती", model.UnitPacket, 25, 5000, 5, 2, []string{"dhoop"}},
	{"Vim Bar", "विम बार", model.UnitPiece, 18, 1000, 6, 2, []string{"bartan sabun", "vim"}},
	{"Harpic 500ml", "हार्पिक", model.UnitPiece, 6, 10000, 3, 2, []string{"harpic"}},
	{"Candles", "मोमबत्ती", model.UnitPacket, 10, 3000, 3, 2, []string{"candle", "mombatti"}},
}

func seedShop(ctx context.Context, tx *sql.Tx, shopID string) error {
	supplierIDs := make([]int64, len(seedSuppliers))
	for i, sup := range seedSuppliers {
		res, err := tx.ExecContext(ctx, `INSERT INTO suppliers (shop_id, name) VALUES (?, ?)`, shopID, sup.name)
		if err != nil {
			return fmt.Errorf("seed supplier: %w", err)
		}
		if supplierIDs[i], err = res.LastInsertId(); err != nil {
			return err
		}
	}
	for _, p := range seedProducts {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO products (shop_id, name, name_hi, unit, stock, price_paise, low_stock_at, supplier_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			shopID, p.name, p.nameHi, string(p.unit), p.stock, p.price, p.lowAt, supplierIDs[p.supplier])
		if err != nil {
			return fmt.Errorf("seed product %s: %w", p.name, err)
		}
		productID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, a := range p.aliases {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO aliases (shop_id, product_id, alias, source) VALUES (?, ?, ?, ?)`,
				shopID, productID, a, aliasSourceSeed); err != nil {
				return fmt.Errorf("seed alias %s: %w", a, err)
			}
		}
	}
	return nil
}
