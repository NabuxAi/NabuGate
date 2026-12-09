import { test } from 'node:test';
import assert from 'node:assert/strict';
import { defaultPhoneCountry, countryFlag, phoneCountries, normalizeRegistrationPhone } from '../src/phone.js';
test('defaults and full country list', () => {
  assert.equal(defaultPhoneCountry('gate.nabuxai.ir', ['en-US']), 'IR');
  assert.equal(defaultPhoneCountry('gate.nabuxai.com', ['ar-OM']), 'OM');
  assert.equal(defaultPhoneCountry('gate.nabuxai.com', ['en']), 'US');
  const list = phoneCountries('fa');
  assert.ok(list.length >= 200);
  assert.equal(list.find(c => c.iso === 'IR').dial, '+98');
  assert.equal(list.find(c => c.iso === 'OM').dial, '+968');
  assert.equal(countryFlag('IR'), '🇮🇷');
});
test('normalizes national, localized and pasted international numbers', () => {
  for (const [raw, iso, expected] of [
    ['09121234567', 'IR', '+989121234567'],
    ['۰۹۱۲۱۲۳۴۵۶۷', 'IR', '+989121234567'],
    ['9121234567', 'IR', '+989121234567'],
    ['91234567', 'OM', '+96891234567'],
    ['+968 9123 4567', 'IR', '+96891234567'],
    ['0098 9121234567', 'OM', '+989121234567'],
    ['4155550100', 'US', '+14155550100'],
    ['07700900123', 'GB', '+447700900123'],
  ]) assert.equal(normalizeRegistrationPhone(raw, iso)?.e164, expected, raw);
  assert.equal(normalizeRegistrationPhone('+96891234567', 'IR')?.country, 'OM');
});
test('rejects short, invalid Iranian, and letter-containing inputs', () => {
  for (const [raw, iso] of [['123', 'IR'], ['02123456789','IR'], ['09121234567x','IR'], ['+0123456789','US']]) {
    assert.equal(normalizeRegistrationPhone(raw, iso), null);
  }
});
