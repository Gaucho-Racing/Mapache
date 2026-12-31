import { Link, createFileRoute } from '@tanstack/react-router'
import { ContactLink, LegalList, LegalPage, LegalSection } from '@/components/legal/legal-page'

export const Route = createFileRoute('/terms')({
  component: Terms,
})

function Terms() {
  return (
    <LegalPage title="Terms of Service" updated="December 23, 2026">
      <p>
        These terms apply to Mapache, the telemetry and data platform built and run by Gaucho Racing, UC Santa
        Barbara&apos;s Formula SAE team, including its website, app, API, and devices that upload to it. By using
        Mapache, you agree to these terms.
      </p>

      <LegalSection title="Your account">
        <p>
          Provide accurate information, keep your password and API keys secret, and tell us if you think someone else
          has access to your account. You are responsible for what happens under your account and the keys you create.
        </p>
      </LegalSection>

      <LegalSection title="Organizations and your data">
        <p>
          Data uploaded to Mapache belongs to the organization that uploaded it. You give Gaucho Racing permission to
          store, process, and display that data only as needed to run Mapache for you. Organization owners decide who
          can join and what each member can see and change.
        </p>
      </LegalSection>

      <LegalSection title="Acceptable use">
        <p>Don&apos;t use Mapache to:</p>
        <LegalList>
          <li>break the law or violate anyone else&apos;s rights;</li>
          <li>access accounts, organizations, or data you haven&apos;t been given access to;</li>
          <li>probe, disrupt, or get around Mapache&apos;s security, rate limits, or other protections;</li>
          <li>upload malware or anything you don&apos;t have the right to share.</li>
        </LegalList>
        <p>We may suspend or remove accounts, devices, or keys that break these terms or put Mapache at risk.</p>
      </LegalSection>

      <LegalSection title="Availability">
        <p>
          Mapache is in early development. Features may change or be removed, and the service may be unavailable at
          times. Keep your own copies of any data you can&apos;t afford to lose.
        </p>
      </LegalSection>

      <LegalSection title="Open source">
        <p>
          Mapache&apos;s source code is available on{' '}
          <a
            href="https://github.com/Gaucho-Racing/Mapache"
            target="_blank"
            rel="noreferrer"
            className="text-hud hover:underline"
          >
            GitHub
          </a>{' '}
          under the MIT License. That license governs the code; these terms govern the service we run.
        </p>
      </LegalSection>

      <LegalSection title="Disclaimers">
        <p>
          Mapache is provided &ldquo;as is&rdquo; without warranties of any kind. To the fullest extent the law allows,
          Gaucho Racing is not liable for any indirect or consequential damages, or for any loss of data, arising from
          your use of Mapache.
        </p>
      </LegalSection>

      <LegalSection title="Changes and contact">
        <p>
          We may update these terms and will change the date above when we do. See our{' '}
          <Link to="/privacy" className="text-hud hover:underline">
            Privacy Policy
          </Link>{' '}
          for how we handle your information. Questions? Contact Gaucho Racing at <ContactLink />.
        </p>
      </LegalSection>
    </LegalPage>
  )
}
