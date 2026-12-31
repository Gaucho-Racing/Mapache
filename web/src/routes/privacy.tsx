import { Link, createFileRoute } from '@tanstack/react-router'
import { ContactLink, LegalList, LegalPage, LegalSection } from '@/components/legal/legal-page'

export const Route = createFileRoute('/privacy')({
  component: Privacy,
})

function Privacy() {
  return (
    <LegalPage title="Privacy Policy" updated="December 24, 2026">
      <p>
        Mapache is the telemetry and data platform built and run by Gaucho Racing, UC Santa Barbara&apos;s Formula SAE
        team. This policy explains what information Mapache collects, how we use it, and the choices you have. It covers
        the Mapache website and app, its API, and the internal tools our team uses to operate it.
      </p>

      <LegalSection title="Information we collect">
        <LegalList>
          <li>
            <strong className="text-foreground">Account details:</strong> your email address, name and, if you add one,
            a profile photo. Your password is stored only as a one-way hash, never in a readable form.
          </li>
          <li>
            <strong className="text-foreground">Team details:</strong> the organizations you create or join, your roles
            in them, and invitations you send, including the email addresses you invite.
          </li>
          <li>
            <strong className="text-foreground">Vehicle and telemetry data:</strong> the vehicles and devices your
            organization sets up, and the data uploaded to Mapache, such as sensor readings recorded by a car.
          </li>
          <li>
            <strong className="text-foreground">Security and usage records:</strong> sign-in times, the IP address and
            browser of each session, and when devices upload data. We use these to keep accounts secure and to
            troubleshoot problems.
          </li>
          <li>
            <strong className="text-foreground">Staff sign-in:</strong> Gaucho Racing members who operate Mapache sign
            in to our internal admin tools with Google. For them we receive their Google account&apos;s email address,
            name, and profile photo, which we use to check that they are allowed in, show who they are, and record what
            they do.
          </li>
        </LegalList>
      </LegalSection>

      <LegalSection title="How we use it">
        <LegalList>
          <li>
            To run Mapache: signing you in, showing your organizations their vehicles and data, and enforcing the access
            each member has.
          </li>
          <li>To send account emails, such as email verification and team invitations.</li>
          <li>To keep Mapache secure and reliable, investigate misuse, and fix problems.</li>
        </LegalList>
        <p>We do not sell your information or use it for advertising.</p>
      </LegalSection>

      <LegalSection title="Who can see it">
        <p>
          Members of an organization can see its vehicles, devices, and telemetry, and the names, email addresses, and
          roles of its other members. Gaucho Racing members who operate Mapache can access stored data when needed to
          run, secure, or support the service.
        </p>
        <p>
          We share information only with service providers that run parts of Mapache for us, such as hosting, network,
          and email delivery providers, and only as needed to provide the service. We may also disclose information if
          the law requires it.
        </p>
      </LegalSection>

      <LegalSection title="Retention and your choices">
        <p>
          We keep account and team information while your account is active. Telemetry belongs to the organization that
          uploaded it and is kept until that organization asks us to delete it. Security records are kept only as long
          as they are useful for keeping Mapache secure.
        </p>
        <p>
          You can update your profile in the app at any time. To get a copy of your information or have your account or
          data deleted, email <ContactLink />.
        </p>
      </LegalSection>

      <LegalSection title="Security">
        <p>
          Mapache encrypts traffic in transit, stores passwords and keys only as hashes, and limits who can access
          stored data. No system is perfectly secure, so please use a strong password that you don&apos;t use elsewhere.
        </p>
      </LegalSection>

      <LegalSection title="Children">
        <p>Mapache is not directed to children under 13, and we do not knowingly collect their information.</p>
      </LegalSection>

      <LegalSection title="Changes and contact">
        <p>
          We may update this policy and will change the date above when we do. Our{' '}
          <Link to="/terms" className="text-hud hover:underline">
            Terms of Service
          </Link>{' '}
          also apply to your use of Mapache. Questions? Contact Gaucho Racing at <ContactLink />.
        </p>
      </LegalSection>
    </LegalPage>
  )
}
