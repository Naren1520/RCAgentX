import { LegalPage, Mail, Section } from "./LegalPage";
import { legal } from "./site";

const processors = [
  { name: "Supabase", does: "Stores accounts and the list of paired laptops, and sends account emails." },
  { name: "LiveKit", does: "Carries the audio of a voice call between your browser and our voice assistant." },
  { name: "Sarvam AI", does: "Turns your speech into text and the assistant's replies into speech during a call." },
  { name: "Google", does: "Runs the Gemini model that decides what the voice assistant says and does, and that writes the answers of the support assistant on the Contact page. When Google's service is unavailable, xAI or Anthropic does the same job in its place." },
  { name: "Razorpay", does: "Takes payment when you pay for a plan." },
  { name: "Sentry", does: "Receives reports when our software fails, so we can fix it." },
];

export function Privacy() {
  return (
    <LegalPage
      title="Privacy policy"
      intro={`${legal.product} lets you reach the coding agents running on your laptop from a phone or another computer. This page says what we collect to do that, what we do not collect, and what you can ask us to do with it.`}
    >
      <Section title="Who is responsible">
        <p>
          {legal.product} is operated by {legal.operator}. For anything about your data, write to <Mail />.
        </p>
      </Section>

      <Section title="What we store">
        <ul>
          <li>
            <strong>Your account.</strong> Your email address and a scrambled (hashed) form of your password. We cannot
            read your password.
          </li>
          <li>
            <strong>Your paired laptops.</strong> The name you gave each laptop, its operating system, when it was paired
            and when it was last connected. We keep only a hash of the laptop&rsquo;s access token, not the token.
          </li>
          <li>
            <strong>Your plan and usage.</strong> Which plan your account is on, and when each voice call started and
            ended, so that the limits of the plan can be applied.
          </li>
          <li>
            <strong>Support chats.</strong> When you use the assistant on the Contact page: the name and email address
            you give, what you type and what the assistant answers. You can delete your chat from that page at any time.
          </li>
          <li>
            <strong>Pairing codes.</strong> A code and the laptop name while a pairing is in progress. Codes expire after
            10 minutes and are cleared soon after.
          </li>
          <li>
            <strong>Service logs.</strong> For each request: the time, the address requested, the result and how long it
            took. Logs do not contain your prompts, your code or your access tokens.
          </li>
          <li>
            <strong>Error reports.</strong> When our software fails we record the error and where in our code it
            happened. These reports do not include your prompts or your code.
          </li>
        </ul>
      </Section>

      <Section title="What we do not store">
        <ul>
          <li>
            <strong>Your code and your conversations with agents.</strong> Transcripts are saved on your laptop. Our
            relay passes messages between your browser and your laptop while both are connected and does not keep them.
          </li>
          <li>
            <strong>Your agent logins.</strong> Agents run under the accounts already signed in on your laptop. Those
            keys never reach us.
          </li>
          <li>
            <strong>Anything from the laptop app beyond what it needs to connect.</strong> The app keeps its access key
            in your operating system&rsquo;s password vault and a log file on the laptop for troubleshooting. The log
            stays on the laptop unless you choose to send it to us. Signing out or uninstalling deletes the key, the
            saved transcripts and the settings.
          </li>
          <li>
            <strong>Recordings of calls.</strong> We do not record or keep the audio or the text of voice calls. We do
            keep when each call started and ended and which laptop it was for, to count the voice minutes in your plan.
          </li>
        </ul>
      </Section>

      <Section title="Payments">
        <p>
          If you pay for a plan, you enter your card or bank details on Razorpay, not on our site. We never see or store
          them. Razorpay receives your email address so it can send receipts. We keep which plan you are on, what you
          pay, when it renews, and Razorpay&apos;s reference for your subscription.
        </p>
        <p>
          We issue an invoice for each payment. It shows your email address and any name, address, state and GSTIN you
          chose to add for invoices. Tax law requires us to keep invoices, so they stay on record for as long as the
          law requires, even after you delete your account.
        </p>
      </Section>

      <Section title="Voice calls">
        <p>
          A voice call cannot work without sending what is said to other companies while the call is on. During a call,
          your audio goes to LiveKit and Sarvam AI, and the text of the conversation goes to Google. When you ask
          about your work, the assistant reads parts of your agent transcripts from your laptop, and those parts go to
          Google too so it can answer. If Google&apos;s service is unavailable, xAI or Anthropic receives that text instead. Each company handles that data under its own terms and may keep it for a
          limited time. If you do not want this, do not start a call. Everything else works without it.
        </p>
        <p>
          Free voice mode uses your browser instead of those companies. Replies are read aloud by voices on your own
          device. To understand what you say, some browsers, including Chrome, send your audio to the browser maker
          (for Chrome, Google) under that company&rsquo;s terms. We do not receive the audio; we only pass the
          resulting text to your laptop, like a typed message.
        </p>
      </Section>

      <Section title="Companies that process data for us">
        <ul>
          {processors.map((p) => (
            <li key={p.name}>
              <strong>{p.name}.</strong> {p.does}
            </li>
          ))}
        </ul>
        <p>We also use a hosting provider to run our servers. We do not sell your data or share it for advertising.</p>
      </Section>

      <Section title="Cookies">
        <p>
          We set cookies only to keep you signed in. There are no advertising or analytics cookies, so there is no
          cookie banner to answer.
        </p>
      </Section>

      <Section title="How long we keep it">
        <ul>
          <li>Account and laptop records: until you delete them or close your account.</li>
          <li>A removed laptop: it loses access at once, and its record is deleted when your account is closed.</li>
          <li>Service logs and error reports: up to 90 days.</li>
          <li>Support chats: until you delete yours, or 180 days after its last message.</li>
          <li>Invoices: for as long as tax law requires, including after your account is closed.</li>
        </ul>
      </Section>

      <Section title="What you can ask for">
        <p>
          You can ask for a copy of the data we hold about you, ask us to correct it, or ask us to delete your account
          and everything stored with it. Write to <Mail /> from the email address on your account. We act within{" "}
          {legal.requestDays} days. You can remove a laptop yourself at any time from the app.
        </p>
      </Section>

      <Section title="Security">
        <p>
          Connections to {legal.product} are encrypted. Each laptop can only be reached by the account it was paired
          with, and whether an agent may change files is decided on the laptop itself and cannot be switched on
          remotely. No system is perfectly secure. If we learn of a breach that affects you, we will tell you.
        </p>
      </Section>

      <Section title="Age">
        <p>{legal.product} is for people aged 18 or over. We do not knowingly collect data from anyone younger.</p>
      </Section>

      <Section title="Changes to this policy">
        <p>
          If we change what we collect or who we share it with, we will update this page and its date, and email you
          before a change that matters takes effect.
        </p>
      </Section>
    </LegalPage>
  );
}
