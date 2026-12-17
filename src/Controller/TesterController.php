<?php

namespace App\Controller;

use Symfony\Bundle\FrameworkBundle\Controller\AbstractController;
use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\RateLimiter\RateLimiterFactory;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Contracts\Cache\CacheInterface;
use Symfony\Contracts\Cache\ItemInterface;
use Symfony\Contracts\HttpClient\Exception\ExceptionInterface;
use Symfony\Contracts\HttpClient\HttpClientInterface;

/**
 * « Testez votre domaine »: the measurements of a relevé, for one domain a
 * reader types. The probing is done by the sonde service (devops/sonde),
 * asked server to server; this page keeps each result a day, so that a
 * domain asked again is not measured again, and counts the measurements each
 * address of origin asks for, so that the page is not a free scanner.
 */
final class TesterController extends AbstractController
{
    public function __construct(
        private readonly HttpClientInterface $http,
        private readonly CacheInterface $cache,
        #[Autowire('%env(SONDE_URL)%')] private readonly string $sondeUrl,
    ) {
    }

    #[Route('/tester', name: 'tester', methods: ['GET', 'HEAD'])]
    public function tester(
        Request $request,
        #[Autowire(service: 'limiter.tester_ip')] RateLimiterFactory $perIp,
        #[Autowire(service: 'limiter.tester_all')] RateLimiterFactory $all,
    ): Response {
        $asked = trim((string) $request->query->get('domaine', ''));
        $domain = '' === $asked ? null : self::normalize($asked);
        $result = null;
        $error = null;

        if ('' !== $asked && null === $domain) {
            $error = "« {$asked} » n'est pas un nom de domaine. Tapez par exemple exemple.fr.";
        } elseif (null !== $domain) {
            $key = 'tester.'.hash('sha256', $domain);
            $result = $this->cache->get($key, function (ItemInterface $item) use ($domain, $request, $perIp, $all, &$error) {
                // Counted only when something is really measured.
                if (!$perIp->create($request->getClientIp() ?? 'unknown')->consume()->isAccepted()
                    || !$all->create('all')->consume()->isAccepted()) {
                    $item->expiresAfter(1);
                    $error = 'Trop de domaines testés depuis votre adresse, ou par tout le monde aujourd\'hui : réessayez plus tard.';

                    return null;
                }
                try {
                    $response = $this->http->request('GET', rtrim($this->sondeUrl, '/').'/sonde', [
                        'query' => ['domaine' => $domain],
                        'timeout' => 60,
                    ]);
                    $data = $response->toArray(false);
                    if (200 !== $response->getStatusCode()) {
                        $item->expiresAfter(1);
                        $error = (string) ($data['erreur'] ?? 'La mesure a échoué.');

                        return null;
                    }
                } catch (ExceptionInterface) {
                    $item->expiresAfter(1);
                    $error = 'La sonde ne répond pas pour le moment : réessayez dans quelques minutes.';

                    return null;
                }
                $item->expiresAfter(86400);

                return $data;
            });
        }

        $response = $this->render('page/tester.html.twig', [
            'asked' => $asked,
            'domain' => $domain,
            'result' => $result,
            'error' => $error,
        ]);
        $response->setPrivate();

        return $response;
    }

    /** What the reader typed, reduced to a domain the way the sonde does it; null when it is none. */
    public static function normalize(string $s): ?string
    {
        $s = strtolower(trim($s));
        $s = preg_replace('~^[a-z][a-z0-9+.-]*://~', '', $s) ?? '';
        $s = substr($s, (int) strrpos('@'.$s, '@'));
        $s = preg_replace('~[/?#].*$~', '', $s) ?? '';
        $s = preg_replace('~:\d+$~', '', $s) ?? '';
        $s = rtrim($s, '.');
        if (str_starts_with($s, 'www.')) {
            $s = substr($s, 4);
        }
        if (\strlen($s) > 253 || !preg_match('~^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$~', $s) || filter_var($s, \FILTER_VALIDATE_IP)) {
            return null;
        }

        return $s;
    }
}
