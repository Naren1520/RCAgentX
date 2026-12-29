import { LegalPage, Mail, Section } from "./LegalPage";
import { legal } from "./site";

export function Terms() {
  return (
    <LegalPage
      title="Terms of use"
      intro={`These terms are the agreement between you and ${legal.operator}, who operates ${legal.product}. By creating an account or using the service you agree to them.`}
    >
      <Section title="What the service does">
        <p>
          {legal.product} connects coding agents running on your own laptop to your browser, so you can read what they
          did and send them instructions. The agents, the accounts they run under and the work they do are yours.{" "}
          {legal.product} carries messages between you and your laptop. It is not the agent.
        </p>
      </Section>

      <Section title="Your account">
        <ul>
          <li>You must be 18 or older.</li>
          <li>Give a real email address you control, and keep your password to yourself.</li>
          <li>You are responsible for what is done through your account and on laptops paired with it.</li>
          <li>Tell us straight away if you think someone else has got into your account.</li>
        </ul>
      </Section>

      <Section title="Pairing laptops">
        <p>
          Only pair a laptop you own or are allowed to control. Pairing lets your account send instructions to agents on
          that laptop. If you allow changes in the laptop app, those agents can change and delete files and run
          commands there. That choice is made on the laptop and is yours.
        </p>
      </Section>

      <Section title="What agents do is your responsibility">
        <p>
          Agents can be wrong. They can misread an instruction, break working code, delete files or run a command you
          did not expect. Voice instructions can be misheard. Review what an agent did before you rely on it, keep your
          work in version control, and keep backups. We are not responsible for what an agent does on your laptop.
        </p>
      </Section>

      <Section title="Paid plans">
        <ul>
          <li>A paid plan is charged every month, in advance, through Razorpay, until you stop renewing.</li>
          <li>Prices include any GST that applies. You get an invoice for each payment on the Plan and usage page.</li>
          <li>
            You can stop renewing at any time on the Plan and usage page. You keep the plan until the end of the month
            you have paid for and are not charged again.
          </li>
          <li>Payments already made are not refunded, except where the law requires it.</li>
          <li>
            If you change to another paid plan, the new one starts and is charged that day, and the time left on the
            old one is not refunded.
          </li>
          <li>If a renewal payment fails, Razorpay tries again. If it keeps failing, your account moves to the free plan.</li>
          <li>We may change a price. A new price applies only to subscriptions started after the change.</li>
        </ul>
      </Section>

      <Section title="What you must not do">
        <ul>
          <li>Reach or control a computer you are not allowed to.</li>
          <li>Use the service to break the law or to harm other people or their systems.</li>
          <li>Try to get into other accounts, or to get around limits and security in the service.</li>
          <li>Overload the service, or resell it without our written agreement.</li>
        </ul>
      </Section>

      <Section title="Other services you use with it">
        <p>
          The coding agents on your laptop come from other companies, and your use of them is under their terms. Voice
          calls use other companies to process speech, as described in the privacy policy.
        </p>
      </Section>

      <Section title="Availability and changes">
        <p>
          We work to keep {legal.product} running, but we do not promise it will always be available or free of faults.
          We may change or remove features. If we plan to shut the service down, we will give notice by email where we
          reasonably can.
        </p>
      </Section>

      <Section title="Ending your use">
        <p>
          You can stop at any time and ask us to delete your account by writing to <Mail />. We may suspend or close an
          account that breaks these terms or puts the service or other people at risk.
        </p>
      </Section>

      <Section title="No warranty">
        <p>
          The service is provided as it is. To the extent the law allows, we give no warranties about it, including that
          it is fit for a particular purpose or that it will be uninterrupted or error free.
        </p>
      </Section>

      <Section title="Limit of liability">
        <p>
          To the extent the law allows, we are not liable for lost data, lost profits, or indirect or consequential
          loss arising from your use of the service, including anything an agent does on your laptop. Our total
          liability to you is limited to the amount you paid us for the service in the 12 months before the claim.
          Nothing in these terms limits liability that cannot be limited by law.
        </p>
      </Section>

      <Section title="Governing law">
        <p>These terms are governed by the laws of {legal.governingLaw}.</p>
      </Section>

      <Section title="Changes to these terms">
        <p>
          We may update these terms. We will change the date on this page and email you before a change that matters
          takes effect. If you keep using the service after that, you accept the new terms.
        </p>
      </Section>
    </LegalPage>
  );
}
