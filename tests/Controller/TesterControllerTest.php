<?php

namespace App\Tests\Controller;

use App\Controller\TesterController;
use PHPUnit\Framework\TestCase;

/**
 * What a reader types on /tester becomes the domain the sonde measures, or
 * is refused before anything is asked of it.
 */
final class TesterControllerTest extends TestCase
{
    public function testTypedNamesBecomeDomains(): void
    {
        foreach ([
            'Example.FR' => 'example.fr',
            'https://www.example.fr/page?x=1' => 'example.fr',
            'contact@sub.example.fr' => 'sub.example.fr',
            'example.fr.' => 'example.fr',
            'example.fr:8443' => 'example.fr',
        ] as $typed => $domain) {
            $this->assertSame($domain, TesterController::normalize($typed), $typed);
        }
    }

    public function testWhatIsNotADomainIsRefused(): void
    {
        foreach (['', 'localhost', '10.0.0.1', 'exa mple.fr', 'évreux.fr', '-a.fr', str_repeat('a', 64).'.fr'] as $typed) {
            $this->assertNull(TesterController::normalize($typed), $typed);
        }
    }
}
