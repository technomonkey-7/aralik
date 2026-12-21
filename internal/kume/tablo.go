package kume

// servis birden çok alan adı kullanan bilinen sitedir. İlk alan kümenin alanıdır.
type servis struct {
	ad      string
	alanlar []string
}

// servisler tablosu. Tabloda olmayan site kayıtlı alan adına göre toplanır.
// sites.google.com tek addır: google.com'un geri kalanı ona katılmaz.
var servisler = []servis{
	{"Discord", []string{"discord.com", "discord.gg", "discordapp.com", "discordapp.net", "discord.media"}},
	{"Pinterest", []string{"pinterest.com", "pinimg.com", "pinterest.com.tr"}},
	{"Roblox", []string{"roblox.com", "rbxcdn.com"}},
	{"Wattpad", []string{"wattpad.com"}},
	{"T24", []string{"t24.com.tr"}},
	{"Pastebin", []string{"pastebin.com"}},
	{"Proton VPN", []string{"protonvpn.com", "proton.me", "protonvpn.ch"}},
	{"NordVPN", []string{"nordvpn.com"}},
	{"Flickr", []string{"flickr.com", "staticflickr.com"}},
	{"MediaFire", []string{"mediafire.com"}},
	{"Google Sites", []string{"sites.google.com"}},
	{"Bitly", []string{"bitly.com", "bit.ly"}},
	{"X", []string{"x.com", "twitter.com", "twimg.com"}},
}

// palet sitenin baş harfinin zeminidir; her renkte beyaz yazı en az 4,5:1 okunur.
var palet = [12]string{
	"#3b5bdb", "#c8102e", "#2e7d32", "#6b3fa0", "#0a6f91", "#a8412a",
	"#8a6500", "#14519a", "#1a6dc2", "#2a7366", "#b23c0c", "#9d174d",
}
