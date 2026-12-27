/* eslint-disable @typescript-eslint/no-require-imports */
const { networkSecurityXml, validate } = require('../../plugins/withCertificatePinning') as {
  networkSecurityXml: (o: { domain: string; pins: string[] }) => string;
  validate: (o: { domain: string; pins: string[] }) => void;
};

const pin = (c: string) => `${c.repeat(43)}=`;

it('requires a backup pin and a well-formed domain', () => {
  expect(() => validate({ domain: 'api.example.com', pins: [pin('A')] })).toThrow('backup');
  expect(() => validate({ domain: 'a<b', pins: [pin('A'), pin('B')] })).toThrow('PIN_DOMAIN');
  expect(() => validate({ domain: 'api.example.com', pins: [pin('A'), 'nope'] })).toThrow('base64');
  expect(networkSecurityXml({ domain: 'api.example.com', pins: [pin('A'), pin('B')] })).toContain(
    `<pin digest="SHA-256">${pin('B')}</pin>`,
  );
});
