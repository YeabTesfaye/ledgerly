import { Card } from '@/components/Card';
import { Screen } from '@/components/Screen';
import { Txt } from '@/components/Text';

// SEC: privacy-note
const SECTIONS = [
  ['What we store', 'Your name, email, a one-way hash of your password, and the households, expenses and payments you add.'],
  ['What we do not collect', 'No location, contacts, photos, advertising ID or analytics.'],
  ['Who sees it', 'Members of a household see its expenses, notes and balances, plus the names and emails of other members.'],
  ['On this phone', 'Only a sign-in token and your app lock choice, kept in the system keychain.'],
  ['Security records', 'Sign-ins and important changes are logged with the network address, to investigate abuse.'],
] as const;

export default function Privacy() {
  return (
    <Screen>
      {SECTIONS.map(([title, body]) => (
        <Card key={title}>
          <Txt variant="heading">{title}</Txt>
          <Txt color="textMuted">{body}</Txt>
        </Card>
      ))}
    </Screen>
  );
}
