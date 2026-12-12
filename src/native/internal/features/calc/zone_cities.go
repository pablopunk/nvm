package calc

import "strings"

// cityZoneData maps city, country and abbreviation names to IANA zones: one zone per line, then its names separated by
// commas. Names are matched without case, dots, hyphens or underscores. The IANA name itself always resolves too.
const cityZoneData = `
Europe/London|london,ldn,uk,united kingdom,england,scotland,edinburgh,glasgow,manchester,birmingham,liverpool,gmt,bst
Europe/Dublin|dublin,ireland
Europe/Lisbon|lisbon,portugal,porto
Europe/Madrid|madrid,spain,barcelona,valencia,seville,bilbao,cet,cest
Europe/Paris|paris,france,lyon,marseille
Europe/Berlin|berlin,germany,munich,frankfurt,hamburg,cologne,stuttgart,dusseldorf
Europe/Amsterdam|amsterdam,netherlands,rotterdam,the hague
Europe/Brussels|brussels,belgium,antwerp
Europe/Luxembourg|luxembourg
Europe/Zurich|zurich,switzerland,geneva,basel,bern
Europe/Vienna|vienna,austria,salzburg
Europe/Rome|rome,italy,milan,naples,turin,florence,venice
Europe/Vatican|vatican
Europe/Malta|malta
Europe/Athens|athens,greece,thessaloniki
Europe/Prague|prague,czech republic,czechia
Europe/Warsaw|warsaw,poland,krakow,gdansk
Europe/Budapest|budapest,hungary
Europe/Bucharest|bucharest,romania
Europe/Sofia|sofia,bulgaria
Europe/Belgrade|belgrade,serbia
Europe/Zagreb|zagreb,croatia
Europe/Ljubljana|ljubljana,slovenia
Europe/Bratislava|bratislava,slovakia
Europe/Copenhagen|copenhagen,denmark
Europe/Stockholm|stockholm,sweden,gothenburg
Europe/Oslo|oslo,norway,bergen
Europe/Helsinki|helsinki,finland
Europe/Tallinn|tallinn,estonia
Europe/Riga|riga,latvia
Europe/Vilnius|vilnius,lithuania
Atlantic/Reykjavik|reykjavik,iceland
Europe/Kyiv|kyiv,kiev,ukraine
Europe/Minsk|minsk,belarus
Europe/Moscow|moscow,russia,saint petersburg,st petersburg,msk
Europe/Istanbul|istanbul,turkey,ankara
Asia/Nicosia|nicosia,cyprus
Atlantic/Canary|canary islands,las palmas,tenerife
Atlantic/Azores|azores
America/New_York|new york,nyc,ny,new york city,boston,washington,washington dc,dc,philadelphia,atlanta,miami,orlando,detroit,charlotte,pittsburgh,et,est,edt,eastern
America/Toronto|toronto,ottawa,montreal,quebec
America/Chicago|chicago,dallas,houston,austin,san antonio,minneapolis,new orleans,kansas city,milwaukee,nashville,st louis,memphis,ct,cst,cdt,central
America/Mexico_City|mexico city,mexico,cdmx,guadalajara,monterrey
America/Denver|denver,salt lake city,albuquerque,boulder,mt,mst,mdt,mountain
America/Phoenix|phoenix,arizona,tucson
America/Edmonton|edmonton,calgary
America/Los_Angeles|los angeles,la,sf,sfo,san francisco,san diego,san jose,seattle,portland,las vegas,sacramento,silicon valley,pt,pst,pdt,pacific
America/Vancouver|vancouver,victoria
America/Anchorage|anchorage,alaska,akst,akdt
Pacific/Honolulu|honolulu,hawaii,hst
America/Halifax|halifax,nova scotia,ast,adt
America/St_Johns|st johns,newfoundland
America/Winnipeg|winnipeg,manitoba
America/Regina|regina,saskatchewan
America/Havana|havana,cuba
America/Jamaica|kingston,jamaica
America/Panama|panama,panama city
America/Costa_Rica|san jose costa rica,costa rica
America/Guatemala|guatemala,guatemala city
America/El_Salvador|san salvador,el salvador
America/Tegucigalpa|tegucigalpa,honduras
America/Managua|managua,nicaragua
America/Santo_Domingo|santo domingo,dominican republic
America/Puerto_Rico|san juan,puerto rico
America/Bogota|bogota,colombia,medellin,cali
America/Lima|lima,peru
America/Guayaquil|guayaquil,quito,ecuador
America/Caracas|caracas,venezuela
America/La_Paz|la paz,bolivia
America/Santiago|santiago,chile,valparaiso
America/Asuncion|asuncion,paraguay
America/Montevideo|montevideo,uruguay
America/Argentina/Buenos_Aires|buenos aires,argentina,cordoba,rosario,baires
America/Sao_Paulo|sao paulo,brazil,rio,rio de janeiro,brasilia,salvador,belo horizonte,brt
America/Manaus|manaus
America/Fortaleza|fortaleza,recife
Africa/Cairo|cairo,egypt,alexandria
Africa/Johannesburg|johannesburg,south africa,pretoria,durban,cape town,sast
Africa/Lagos|lagos,nigeria,abuja
Africa/Nairobi|nairobi,kenya,eat
Africa/Addis_Ababa|addis ababa,ethiopia
Africa/Dar_es_Salaam|dar es salaam,tanzania
Africa/Kampala|kampala,uganda
Africa/Accra|accra,ghana
Africa/Abidjan|abidjan,ivory coast
Africa/Dakar|dakar,senegal
Africa/Casablanca|casablanca,morocco,rabat,marrakech
Africa/Algiers|algiers,algeria
Africa/Tunis|tunis,tunisia
Africa/Tripoli|tripoli,libya
Africa/Khartoum|khartoum,sudan
Africa/Kinshasa|kinshasa,congo
Africa/Luanda|luanda,angola
Africa/Maputo|maputo,mozambique
Africa/Harare|harare,zimbabwe
Africa/Lusaka|lusaka,zambia
Indian/Mauritius|mauritius
Indian/Maldives|maldives,male
Asia/Dubai|dubai,uae,abu dhabi,united arab emirates,gst
Asia/Riyadh|riyadh,saudi arabia,jeddah,mecca
Asia/Qatar|doha,qatar
Asia/Kuwait|kuwait
Asia/Bahrain|manama,bahrain
Asia/Muscat|muscat,oman
Asia/Baghdad|baghdad,iraq
Asia/Tehran|tehran,iran
Asia/Jerusalem|jerusalem,tel aviv,israel
Asia/Amman|amman,jordan
Asia/Beirut|beirut,lebanon
Asia/Damascus|damascus,syria
Asia/Kabul|kabul,afghanistan
Asia/Karachi|karachi,pakistan,lahore,islamabad,pkt
Asia/Kolkata|kolkata,calcutta,india,mumbai,bombay,delhi,new delhi,bangalore,bengaluru,chennai,hyderabad,pune,ist
Asia/Dhaka|dhaka,bangladesh
Asia/Kathmandu|kathmandu,nepal
Asia/Colombo|colombo,sri lanka
Asia/Yangon|yangon,rangoon,myanmar
Asia/Bangkok|bangkok,thailand,phuket
Asia/Ho_Chi_Minh|ho chi minh,saigon,vietnam,hanoi
Asia/Phnom_Penh|phnom penh,cambodia
Asia/Vientiane|vientiane,laos
Asia/Kuala_Lumpur|kuala lumpur,malaysia
Asia/Singapore|singapore,sgt
Asia/Jakarta|jakarta,indonesia,wib
Asia/Makassar|makassar,bali,denpasar
Asia/Manila|manila,philippines
Asia/Hong_Kong|hong kong,hk,hkt
Asia/Macau|macau
Asia/Shanghai|shanghai,china,beijing,shenzhen,guangzhou,chengdu,cst china
Asia/Taipei|taipei,taiwan
Asia/Seoul|seoul,south korea,korea,busan,kst
Asia/Pyongyang|pyongyang,north korea
Asia/Tokyo|tokyo,japan,osaka,kyoto,yokohama,nagoya,sapporo,jst,jp
Asia/Ulaanbaatar|ulaanbaatar,ulan bator,mongolia
Asia/Almaty|almaty,kazakhstan
Asia/Tashkent|tashkent,uzbekistan
Asia/Baku|baku,azerbaijan
Asia/Tbilisi|tbilisi,georgia country
Asia/Yerevan|yerevan,armenia
Asia/Vladivostok|vladivostok
Asia/Novosibirsk|novosibirsk
Asia/Yekaterinburg|yekaterinburg
Australia/Sydney|sydney,australia,melbourne,canberra,hobart,aest,aedt
Australia/Brisbane|brisbane,gold coast,queensland
Australia/Perth|perth,awst
Australia/Adelaide|adelaide,acst,acdt
Australia/Darwin|darwin
Pacific/Auckland|auckland,new zealand,wellington,christchurch,nz,nzst,nzdt
Pacific/Fiji|fiji,suva
Pacific/Guam|guam
Pacific/Port_Moresby|port moresby,papua new guinea
Pacific/Tahiti|tahiti
Pacific/Tongatapu|tonga
Pacific/Apia|samoa,apia
UTC|utc,z,zulu,universal
`

// loadCityZones reads cityZoneData into add: the zone, then each of its names.
func loadCityZones(add func(zone string, names ...string)) {
	for _, line := range strings.Split(cityZoneData, "\n") {
		zone, names, found := strings.Cut(strings.TrimSpace(line), "|")
		if !found {
			continue
		}
		add(zone, strings.Split(names, ",")...)
	}
}
