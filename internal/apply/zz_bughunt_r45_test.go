package apply

import "testing"

// uses apxClean/apxFlagged of zz_bughunt_r44_test.go

func TestR45MonthsInTurkishLists(t *testing.T) {
	apxClean(t, [][2]string{
		{"Mart ayında sayım yaptı", "Counted the stock in March."}, // control
		{"Ocak, şubat ve mart aylarında sayım yaptı", "Counted the stock in January, February and March."},
		{"Her yıl mart ve nisan aylarında sayım yaptı", "Counted the stock in March and April every year."},
		{"Eylül ve ekimde fuar düzenledi", "Organised fairs in September and October."},
	})
	apxFlagged(t, [][2]string{
		{"Sayım yaptı", "Counted the stock in March."}, // control
		{"Sayım yaptı", "Counted the stock during March."},
		{"Sayım yaptı", "Led the March stock count."},
		{"Sayım yaptı", "Yıllık Mart sayımını yaptı."},
	})
}

func TestR45QuantityWords(t *testing.T) {
	apxClean(t, [][2]string{
		{"Fireyi yarı yarıya azalttı", "Halved waste."}, // control
		{"Cut waste in half", "Halved waste."},
		{"Cut waste in half", "Fireyi yarıya indirdi."},
		{"Bekleme süresini yarıladı", "Halved the waiting time."},
		{"Served twice as many customers", "Doubled the number of customers served."},
		{"Grew sales from 100 to 200 units", "Doubled sales from 100 to 200 units."},
		{"On binlerce kullanıcıya hizmet verdi", "Served tens of thousands of users."},
		{"Yüzbinlerce lira tahsil etti", "Collected hundreds of thousands of lira."},
	})
	apxFlagged(t, [][2]string{
		{"Satışları artırdı", "Doubled sales."}, // control
		{"Satışları artırdı", "Quadrupled sales."},
		{"Masrafları azalttı", "Cut costs in half."},
		{"Kullanıcılara hizmet verdi", "Served millions of users."},
		{"Kullanıcılara hizmet verdi", "Milyonlarca kullanıcıya hizmet verdi."},
		{"Öğrencilere ders verdi", "Yüzden fazla öğrenciye ders verdi."},
	})
}

func TestR45EuroIsNotEurope(t *testing.T) {
	apxFlagged(t, [][2]string{
		{"Kasada günde 5.000 TL ciro yaptı", "Handled daily takings from European customers."}, // control
		{"Kasada günde 5.000 euro ciro yaptı", "Handled daily takings from European customers."},
		{"Kasada günde 5.000 € ciro yaptı", "Handled daily takings across Europe."},
	})
}

func TestR45Countries(t *testing.T) {
	apxClean(t, [][2]string{
		{"Almanya'ya ihracat yaptı", "Exported goods to Germany."}, // control
		{"Amerika'ya ihracat yaptı", "Exported goods to the USA."},
		{"ABD'ye ihracat yaptı", "Exported goods to America."},
		{"Birleşik Krallık'a ihracat yaptı", "Exported goods to the UK."},
		{"Birleşik Arap Emirlikleri'ne ihracat yaptı", "Exported goods to the United Arab Emirates."},
		{"Avrupa Birliği projeleri yazdı", "Wrote EU projects."},
		{"Kanada'ya ihracat yaptı", "Exported goods to Canada."},
		{"İsrail'e ihracat yaptı", "Exported goods to Israel."},
	})
}

func TestR45CompoundHalves(t *testing.T) {
	apxClean(t, [][2]string{
		{"İki buçuk milyon paket sevk etti", "Shipped 2.5 million parcels."}, // control
		{"On iki buçuk milyon paket sevk etti", "Shipped 12.5 million parcels."},
		{"Yirmi iki buçuk ton yük taşıdı", "Carried 22.5 tonnes of cargo."},
	})
	apxFlagged(t, [][2]string{
		{"On üç buçuk milyon paket sevk etti", "Shipped 12.5 million parcels."}, // control
		{"On iki buçuk milyon paket sevk etti", "Shipped 2.5 million parcels."},
	})
}
