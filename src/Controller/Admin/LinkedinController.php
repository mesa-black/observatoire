<?php

namespace App\Controller\Admin;

use App\Entity\LinkedinPost;
use App\Releve\PreviewLinks;
use App\Releve\ReleveRepository;
use App\Repository\LinkedinPostRepository;
use Doctrine\ORM\EntityManagerInterface;
use Psr\Clock\ClockInterface;
use Symfony\Bundle\FrameworkBundle\Controller\AbstractController;
use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\Exception\BadRequestHttpException;
use Symfony\Component\HttpKernel\Exception\NotFoundHttpException;
use Symfony\Component\Routing\Attribute\Route;

/**
 * The LinkedIn post of a relevé: written here, previewed as LinkedIn will
 * show it, copied by hand. What the preview cannot know it says: whether the
 * page will be online when the post goes out, whether its sharing card exists,
 * and where LinkedIn's own inspector reads the link before publication.
 */
final class LinkedinController extends AbstractController
{
    /** LinkedIn's own limit for a post. */
    public const int LIMIT = 3000;

    #[Route('/admin/releve/{number}/linkedin', name: 'admin_releve_linkedin', requirements: ['number' => '\d+'], methods: ['GET', 'POST'])]
    public function edit(
        int $number,
        Request $request,
        ReleveRepository $releves,
        LinkedinPostRepository $posts,
        EntityManagerInterface $em,
        PreviewLinks $links,
        ClockInterface $clock,
        #[Autowire('%env(SITE_URL)%')] string $siteUrl,
        #[Autowire('%kernel.project_dir%/public')] string $publicDir,
    ): Response {
        $releve = $releves->find($number) ?? throw new NotFoundHttpException();
        $post = $posts->forReleve($number);

        if ($request->isMethod('POST')) {
            if (!$this->isCsrfTokenValid('linkedin-'.$number, (string) $request->request->get('_token'))) {
                throw new BadRequestHttpException('Invalid CSRF token.');
            }
            $body = rtrim(str_replace("\r\n", "\n", (string) $request->request->get('body')));
            if ('' === trim($body)) {
                if (null !== $post) {
                    $em->remove($post);
                }
                $this->addFlash('ok', 'Texte effacé.');
            } else {
                null === $post ? $em->persist(new LinkedinPost($number, $body, $clock->now())) : $post->rewrite($body, $clock->now());
                $this->addFlash('ok', 'Texte enregistré.');
            }
            $em->flush();

            return $this->redirectToRoute('admin_releve_linkedin', ['number' => $number]);
        }

        $now = $clock->now();
        $published = $releve->isPublishedAt($now);
        $url = $siteUrl.$this->generateUrl('releve', ['number' => $number]);
        // Before publication the public address is a 404: LinkedIn's inspector
        // reads the signed preview link instead, same page, same card.
        $inspected = $published ? $url : $siteUrl.$this->generateUrl('apercu', ['number' => $number, 'token' => $links->token($number)]);
        $card = '/cards/releve-'.$number.'.png';

        return $this->render('admin/linkedin.html.twig', [
            'releve' => $releve,
            'body' => $post?->getBody() ?? '',
            'updated' => $post?->getUpdatedAt(),
            'url' => $url,
            'inspector' => 'https://www.linkedin.com/post-inspector/inspect/'.rawurlencode($inspected),
            'card' => is_file($publicDir.$card) ? $card : null,
            'state' => $published ? 'publie' : ($releve->draft ? 'draft' : 'a-venir'),
            'limit' => self::LIMIT,
        ]);
    }
}
