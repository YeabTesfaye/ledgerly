// SEC: network-certificate-pinning (optional, off by default)
// Pins the SHA-256 of the server's public key (SPKI) using each platform's own
// network stack. Needs a development or release build: Expo Go cannot be
// reconfigured, so pinning has no effect there.
const { mkdirSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { withAndroidManifest, withDangerousMod, withInfoPlist } = require('expo/config-plugins');

function validate({ domain, pins }) {
  if (!/^[a-z0-9.-]+$/i.test(domain)) throw new Error('PIN_DOMAIN must be a host name');
  // Two at least: with a single pin, losing that key locks every user out.
  if (pins.length < 2) throw new Error('PIN_SHA256 needs a primary and a backup pin, comma separated');
  if (!pins.every((pin) => /^[A-Za-z0-9+/]{43}=$/.test(pin))) {
    throw new Error('Each pin must be a base64 SHA-256 hash');
  }
}

function networkSecurityXml({ domain, pins }) {
  const lines = pins.map((pin) => `      <pin digest="SHA-256">${pin}</pin>`).join('\n');
  return `<?xml version="1.0" encoding="utf-8"?>
<network-security-config>
  <domain-config cleartextTrafficPermitted="false">
    <domain includeSubdomains="false">${domain}</domain>
    <pin-set>
${lines}
    </pin-set>
  </domain-config>
</network-security-config>
`;
}

function withCertificatePinning(config, options) {
  validate(options);
  config = withInfoPlist(config, (c) => {
    c.modResults.NSAppTransportSecurity = {
      ...c.modResults.NSAppTransportSecurity,
      NSPinnedDomains: {
        [options.domain]: {
          NSPinnedLeafIdentities: options.pins.map((pin) => ({ 'SPKI-SHA256-BASE64': pin })),
        },
      },
    };
    return c;
  });
  config = withDangerousMod(config, [
    'android',
    (c) => {
      const dir = join(c.modRequest.platformProjectRoot, 'app/src/main/res/xml');
      mkdirSync(dir, { recursive: true });
      writeFileSync(join(dir, 'network_security_config.xml'), networkSecurityXml(options));
      return c;
    },
  ]);
  return withAndroidManifest(config, (c) => {
    c.modResults.manifest.application[0].$['android:networkSecurityConfig'] = '@xml/network_security_config';
    return c;
  });
}

module.exports = { withCertificatePinning, networkSecurityXml, validate };
