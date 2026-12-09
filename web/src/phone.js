import { getCountries, getCountryCallingCode, parsePhoneNumberFromString } from 'libphonenumber-js/min';

const countries = getCountries();
const supported = new Set(countries);

export function defaultPhoneCountry(host, languages = []) {
  if (/\.ir$/i.test(host)) return 'IR';
  for (const lang of languages) {
    try {
      const region = new Intl.Locale(lang).region;
      if (supported.has(region)) return region;
    } catch { /* an unsupported browser locale is not a country */ }
  }
  return 'US';
}

export function countryFlag(iso) {
  return String.fromCodePoint(...[...iso].map(c => 0x1f1e6 + c.charCodeAt(0) - 65));
}

export function phoneCountries(locale) {
  let names;
  try { names = new Intl.DisplayNames([locale || 'en'], { type: 'region' }); }
  catch { names = new Intl.DisplayNames(['en'], { type: 'region' }); }
  return countries.map(iso => ({
    iso, flag: countryFlag(iso), dial: '+' + getCountryCallingCode(iso), name: names.of(iso) || iso,
  })).sort((a, b) => a.name.localeCompare(b.name));
}

export function latinPhoneDigits(raw) {
  return String(raw).replace(/[۰-۹٠-٩]/g, c => String(c.charCodeAt(0) - (c >= '۰' ? 1776 : 1632)));
}

export function normalizeRegistrationPhone(raw, iso) {
  let input = latinPhoneDigits(raw).trim();
  if (input.startsWith('00')) input = '+' + input.slice(2);
  if (!/^[+0-9 ().-]+$/.test(input) || !supported.has(iso)) return null;
  const number = parsePhoneNumberFromString(input, { defaultCountry: iso, extract: false });
  if (!number?.isPossible()) return null;
  // Match the server's mobile-only rule in Iran and its international length rule.
  if (number.countryCallingCode === '98' && !/^9[0-9]{9}$/.test(number.nationalNumber)) return null;
  if (number.number.length < 9 || number.number.length > 16) return null;
  return { e164: number.number, country: number.country || iso, national: number.nationalNumber };
}
