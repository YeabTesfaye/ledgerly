// Extends app.json. Certificate pinning is added only when you ask for it, by
// setting PIN_DOMAIN and PIN_SHA256 at build time. See docs/SECURITY.md.
const { withCertificatePinning } = require('./plugins/withCertificatePinning');

module.exports = ({ config }) => {
  const domain = process.env.PIN_DOMAIN;
  if (!domain) return config;
  const pins = (process.env.PIN_SHA256 ?? '').split(',').filter(Boolean);
  return withCertificatePinning(config, { domain, pins });
};
