package calc

import "math"

// addExtendedUnits registers the units beyond the 1.x set: finer lengths, masses, volumes and times, and the area,
// speed, pressure, energy, power, angle and fuel economy dimensions.
func addExtendedUnits(units map[string]unit, add linearAdder) {
	addMoreBasics(add)
	addAreaUnits(add)
	addSpeedUnits(add)
	addPressureUnits(add)
	addEnergyPowerUnits(add)
	addAngleUnits(add)
	addFuelEconomyUnits(units)
}

// addMoreBasics adds the metric prefixes and customary units the 1.x set lacks.
func addMoreBasics(add linearAdder) {
	add(dimensionLength, "nm", 1e-9, "nm", "nanometer", "nanometers", "nanometre", "nanometres")
	add(dimensionLength, "µm", 1e-6, "um", "µm", "μm", "micron", "microns", "micrometer", "micrometers")
	add(dimensionLength, "dm", 0.1, "dm", "decimeter", "decimeters")
	add(dimensionLength, "nmi", 1852, "nmi", "nauticalmile", "nauticalmiles")
	add(dimensionMass, "µg", 1e-9, "ug", "µg", "μg", "microgram", "micrograms")
	add(dimensionMass, "t", 1000, "t", "tonne", "tonnes")
	add(dimensionMass, "st", 6.35029318, "st", "stone")
	add(dimensionMass, "ton", 907.18474, "ton", "tons")
	add(dimensionVolume, "dl", 0.1, "dl", "deciliter", "deciliters")
	add(dimensionVolume, "cl", 0.01, "cl", "centiliter", "centiliters")
	add(dimensionVolume, "cm³", 0.001, "cm3", "cc")
	add(dimensionVolume, "m³", 1000, "m3")
	add(dimensionVolume, "fl oz", 0.0295735295625, "floz", "fluidounce", "fluidounces")
	add(dimensionVolume, "qt", 0.946352946, "qt")
	add(dimensionVolume, "pt", 0.473176473, "pt")
	add(dimensionData, "PB", 1e15, "pb", "petabyte", "petabytes")
	add(dimensionData, "PiB", 1<<50, "pib", "pebibyte", "pebibytes")
	add(dimensionData, "bit", 0.125, "bit", "bits")
	add(dimensionTime, "ns", 1e-9, "ns", "nanosecond", "nanoseconds")
	add(dimensionTime, "µs", 1e-6, "us", "µs", "μs", "microsecond", "microseconds")
	add(dimensionTime, "day", 86400, "d")
	add(dimensionTime, "week", 604800, "wk", "wks")
	add(dimensionTime, "month", 2629800, "month", "months", "mo")
	add(dimensionTime, "year", 31557600, "year", "years", "yr", "yrs", "y")
}

// addAreaUnits registers areas, base square metre.
func addAreaUnits(add linearAdder) {
	add(dimensionArea, "mm²", 1e-6, "mm2", "sqmm", "sq mm", "sq millimeter", "sq millimeters")
	add(dimensionArea, "cm²", 1e-4, "cm2", "sqcm", "sq cm", "sq centimeter", "sq centimeters")
	add(dimensionArea, "m²", 1, "m2", "sqm", "sq m", "sq meter", "sq meters", "sq metre", "sq metres")
	add(dimensionArea, "km²", 1e6, "km2", "sqkm", "sq km", "sq kilometer", "sq kilometers")
	add(dimensionArea, "ha", 1e4, "ha", "hectare", "hectares")
	add(dimensionArea, "acre", 4046.8564224, "acre", "acres", "ac")
	add(dimensionArea, "ft²", 0.09290304, "ft2", "sqft", "sq ft", "sq foot", "sq feet")
	add(dimensionArea, "in²", 0.00064516, "in2", "sqin", "sq in", "sq inch", "sq inches")
	add(dimensionArea, "yd²", 0.83612736, "yd2", "sqyd", "sq yd", "sq yard", "sq yards")
	add(dimensionArea, "mi²", 2589988.110336, "mi2", "sqmi", "sq mi", "sq mile", "sq miles")
}

// addSpeedUnits registers speeds, base metre per second.
func addSpeedUnits(add linearAdder) {
	add(dimensionSpeed, "m/s", 1, "m/s", "mps")
	add(dimensionSpeed, "km/h", 1000.0/3600, "km/h", "kmh", "kph", "kmph")
	add(dimensionSpeed, "mph", 0.44704, "mph", "mi/h")
	add(dimensionSpeed, "ft/s", 0.3048, "ft/s", "fps")
	add(dimensionSpeed, "kn", 1852.0/3600, "kn", "kt", "kts", "knot", "knots")
	add(dimensionSpeed, "Mach", 340.29, "mach")
}

// addPressureUnits registers pressures, base pascal.
func addPressureUnits(add linearAdder) {
	add(dimensionPressure, "Pa", 1, "pa", "pascal", "pascals")
	add(dimensionPressure, "hPa", 100, "hpa", "hectopascal", "hectopascals")
	add(dimensionPressure, "kPa", 1000, "kpa", "kilopascal", "kilopascals")
	add(dimensionPressure, "MPa", 1e6, "mpa", "megapascal", "megapascals")
	add(dimensionPressure, "bar", 1e5, "bar", "bars")
	add(dimensionPressure, "mbar", 100, "mbar", "millibar", "millibars")
	add(dimensionPressure, "atm", 101325, "atm", "atmosphere", "atmospheres")
	add(dimensionPressure, "psi", 6894.757293168, "psi")
	add(dimensionPressure, "mmHg", 133.322387415, "mmhg", "torr")
	add(dimensionPressure, "inHg", 3386.389, "inhg")
}

// addEnergyPowerUnits registers energies (base joule) and powers (base watt).
func addEnergyPowerUnits(add linearAdder) {
	add(dimensionEnergy, "J", 1, "j", "joule", "joules")
	add(dimensionEnergy, "kJ", 1000, "kj", "kilojoule", "kilojoules")
	add(dimensionEnergy, "MJ", 1e6, "mj", "megajoule", "megajoules")
	add(dimensionEnergy, "cal", 4.184, "cal", "calorie", "calories")
	add(dimensionEnergy, "kcal", 4184, "kcal", "kcals", "kilocalorie", "kilocalories")
	add(dimensionEnergy, "Wh", 3600, "wh", "watthour", "watthours")
	add(dimensionEnergy, "kWh", 3.6e6, "kwh", "kilowatthour", "kilowatthours")
	add(dimensionEnergy, "BTU", 1055.05585262, "btu", "btus")
	add(dimensionEnergy, "eV", 1.602176634e-19, "ev", "electronvolt", "electronvolts")
	add(dimensionPower, "W", 1, "w", "watt", "watts")
	add(dimensionPower, "kW", 1000, "kw", "kilowatt", "kilowatts")
	add(dimensionPower, "MW", 1e6, "mw", "megawatt", "megawatts")
	add(dimensionPower, "GW", 1e9, "gw", "gigawatt", "gigawatts")
	add(dimensionPower, "hp", 745.69987158227, "hp", "horsepower")
}

// addAngleUnits registers angles, base radian.
func addAngleUnits(add linearAdder) {
	add(dimensionAngle, "rad", 1, "rad", "radian", "radians")
	add(dimensionAngle, "°", math.Pi/180, "deg", "degree", "degrees", "°")
	add(dimensionAngle, "grad", math.Pi/200, "grad", "gon", "gradian", "gradians")
	add(dimensionAngle, "turn", 2*math.Pi, "turn", "turns", "rev", "revolution", "revolutions")
	add(dimensionAngle, "arcmin", math.Pi/10800, "arcmin", "arcminute", "arcminutes")
	add(dimensionAngle, "arcsec", math.Pi/648000, "arcsec", "arcsecond", "arcseconds")
}

// addFuelEconomyUnits registers fuel economy, base kilometres per litre. L/100km is the reciprocal of distance per
// volume, so it converts through a division; a zero value has no counterpart and the conversion is refused.
func addFuelEconomyUnits(units map[string]unit) {
	perVolume := func(symbol string, kmPerLitre float64, aliases ...string) {
		addUnit(units, unit{
			dimension: dimensionFuel, symbol: symbol,
			toBase:   func(value float64) float64 { return value * kmPerLitre },
			fromBase: func(value float64) float64 { return value / kmPerLitre },
		}, aliases)
	}
	perVolume("mpg", 0.425143707, "mpg", "mpgus")
	perVolume("mpg (UK)", 0.354006189, "mpguk")
	perVolume("km/L", 1, "km/l", "kpl")
	reciprocal := func(value float64) float64 { return 100 / value }
	addUnit(units, unit{dimension: dimensionFuel, symbol: "L/100km", toBase: reciprocal, fromBase: reciprocal},
		[]string{"l/100km", "l100km", "lp100km"})
}
