<?php

namespace App\Tests\Controller;

use Doctrine\ORM\EntityManagerInterface;
use Doctrine\ORM\Tools\SchemaTool;
use Symfony\Bundle\FrameworkBundle\KernelBrowser;
use Symfony\Bundle\FrameworkBundle\Test\WebTestCase;

/** The LinkedIn post of a relevé: written, kept, and what the page says around it. */
final class LinkedinAdminTest extends WebTestCase
{
    use LogsInAdmin;

    public function testTheTextIsKeptAndMarkedInTheTable(): void
    {
        $client = $this->loggedIn();
        $client->request('GET', '/admin/releve/1/linkedin');
        $this->assertResponseIsSuccessful();
        $this->assertSelectorTextContains('h1', 'relevé n° 1');

        $client->submitForm('Enregistrer', ['body' => "Le relevé n° 1 est en ligne.\r\n\r\n#pqc"]);
        $this->assertResponseRedirects('/admin/releve/1/linkedin');
        $client->followRedirect();
        $this->assertSelectorTextContains('.flash', 'Texte enregistré');
        $this->assertSame("Le relevé n° 1 est en ligne.\n\n#pqc", $client->getCrawler()->filter('textarea[name="body"]')->text(null, false));

        $client->request('GET', '/admin/releves');
        $this->assertSelectorTextContains('#releve-1', 'LinkedIn ✓');
        $this->assertSelectorTextNotContains('#releve-2', 'LinkedIn ✓');

        // An empty text removes it.
        $client->request('GET', '/admin/releve/1/linkedin');
        $client->submitForm('Enregistrer', ['body' => '  ']);
        $client->followRedirect();
        $this->assertSelectorTextContains('.flash', 'Texte effacé');
        $client->request('GET', '/admin/releves');
        $this->assertSelectorTextNotContains('#releve-1', 'LinkedIn ✓');
    }

    public function testTheDashboardShowsTheTextOfEachReleveToCome(): void
    {
        $client = $this->loggedIn();
        $client->request('GET', '/admin');
        // Relevé 2 is to come, relevé 3 a draft: both still without a text.
        $this->assertSelectorTextContains('.a-venir', 'Écrire le post LinkedIn');

        $client->request('GET', '/admin/releve/2/linkedin');
        $client->submitForm('Enregistrer', ['body' => 'Le relevé n° 2 arrive.']);
        $client->request('GET', '/admin');
        $this->assertSelectorTextContains('.a-venir-linkedin .extrait', 'Le relevé n° 2 arrive.');
    }

    public function testAPublishedRelevePointsAtItsPublicAddress(): void
    {
        $client = $this->loggedIn();
        $client->request('GET', '/admin/releve/1/linkedin');

        $this->assertSelectorTextContains('.badge', 'publié');
        $inspector = $client->getCrawler()->filter('a[href^="https://www.linkedin.com/post-inspector/inspect/"]')->attr('href') ?? '';
        $this->assertStringEndsWith(rawurlencode('/releve/1'), $inspector);
    }

    public function testADraftIsInspectedThroughItsSignedLinkAndSaysSo(): void
    {
        $client = $this->loggedIn();
        $client->request('GET', '/admin/releve/3/linkedin');

        $this->assertSelectorTextContains('.badge', 'brouillon');
        $inspector = $client->getCrawler()->filter('a[href^="https://www.linkedin.com/post-inspector/inspect/"]')->attr('href') ?? '';
        $this->assertStringContainsString(rawurlencode('/apercu/3/'), $inspector);
    }

    public function testAReleveWithoutACardSaysSo(): void
    {
        $client = $this->loggedIn();
        $client->request('GET', '/admin/releve/3/linkedin');
        $has = is_file(\dirname(__DIR__, 2).'/public/cards/releve-3.png');
        $this->assertSame(!$has, str_contains((string) $client->getResponse()->getContent(), 'Pas de carte de partage'));
    }

    public function testAForgedFormIsRefused(): void
    {
        $client = $this->loggedIn();
        $client->request('POST', '/admin/releve/1/linkedin', ['body' => 'x', '_token' => 'forged']);
        $this->assertResponseStatusCodeSame(400);
    }

    public function testAnUnknownReleveIs404(): void
    {
        $client = $this->loggedIn();
        $client->request('GET', '/admin/releve/99/linkedin');
        $this->assertResponseStatusCodeSame(404);
    }

    private function loggedIn(): KernelBrowser
    {
        $client = static::createClient();
        $client->disableReboot();
        $em = static::getContainer()->get(EntityManagerInterface::class);
        $tool = new SchemaTool($em);
        $tool->dropDatabase();
        $tool->createSchema($em->getMetadataFactory()->getAllMetadata());
        $this->logInAdmin($client);

        return $client;
    }
}
